package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
	csvservice "github.com/jwhumphries/readwillbe/internal/service/csv"
	"github.com/jwhumphries/readwillbe/internal/views"
)

// Upload and field limits for plans.
const (
	MaxCSVFileSize   = 10 * 1024 * 1024 // 10MB
	MaxTitleLength   = 500
	MaxContentLength = 2000
)

// PlansListHandler renders the user's plans, split into in progress and completed.
func (a *API) PlansListHandler(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	plans, err := a.Repo.PlansForUser(c.Request().Context(), user.ID)
	if err != nil {
		return fmt.Errorf("loading plans: %w", err)
	}

	// Separate into in-progress and completed plans
	var inProgressPlans, completedPlans []model.Plan
	for _, plan := range plans {
		if plan.IsComplete() {
			completedPlans = append(completedPlans, plan)
		} else {
			inProgressPlans = append(inProgressPlans, plan)
		}
	}

	return render(c, 200, views.PlansPage(a.page(), &user, inProgressPlans, completedPlans))
}

// CreatePlanForm renders the CSV plan upload form.
func (a *API) CreatePlanForm(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	return render(c, 200, views.CreatePlanPage(a.page(), &user, nil))
}

// maxDraftBytes caps the encoded draft stored on a session row.
const maxDraftBytes = 1 << 20

var errDraftTooLarge = echo.NewHTTPError(http.StatusRequestEntityTooLarge, "draft plan is too large")

// draftData is the in-progress manual plan kept on the session row.
type draftData struct {
	Title    string
	Readings []views.ManualReading
}

func getDraftData(c *echo.Context, repo *repository.Repo) (string, []views.ManualReading, error) {
	sess, ok := mw.GetSession(c)
	if !ok {
		return "", nil, errors.New("no session")
	}
	raw, err := repo.SessionDraft(c.Request().Context(), sess.ID)
	if err != nil {
		return "", nil, err
	}
	var draft draftData
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &draft); err != nil {
			c.Logger().Error("decoding draft", "error", err)
			return "", nil, err
		}
	}
	if draft.Readings == nil {
		draft.Readings = []views.ManualReading{}
	}
	c.Logger().Debug("loaded draft", "title", draft.Title, "readings", len(draft.Readings))
	return draft.Title, draft.Readings, nil
}

func saveDraftData(c *echo.Context, repo *repository.Repo, title string, readings []views.ManualReading) error {
	sess, ok := mw.GetSession(c)
	if !ok {
		return errors.New("no session")
	}
	data, err := json.Marshal(draftData{Title: title, Readings: readings})
	if err != nil {
		return err
	}
	if len(data) > maxDraftBytes {
		return errDraftTooLarge
	}
	if err := repo.SaveSessionDraft(c.Request().Context(), sess.ID, string(data)); err != nil {
		c.Logger().Error("saving draft", "error", err)
		return err
	}
	c.Logger().Debug("saved draft", "title", title, "readings", len(readings))
	return nil
}

func clearDraftData(c *echo.Context, repo *repository.Repo) error {
	sess, ok := mw.GetSession(c)
	if !ok {
		return errors.New("no session")
	}
	if err := repo.SaveSessionDraft(c.Request().Context(), sess.ID, ""); err != nil {
		return err
	}
	return nil
}

// ManualPlanForm renders the manual plan form with the session's draft.
func (a *API) ManualPlanForm(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	title, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}
	return render(c, 200, views.ManualPlanPage(a.page(), &user, title, readings, nil))
}

// UpdateDraftTitle saves the draft plan's title.
func (a *API) UpdateDraftTitle(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	title := c.FormValue("title")
	if len(title) > MaxTitleLength {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Title exceeds maximum length of %d characters", MaxTitleLength))
	}
	if title != "" && csvservice.IsFormulaInjection(title) {
		return echo.NewHTTPError(http.StatusBadRequest, "Title cannot start with formula characters (=, +, -, @)")
	}

	_, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}
	if err := saveDraftData(c, a.Repo, title, readings); err != nil {
		return fmt.Errorf("saving draft: %w", err)
	}
	return c.NoContent(http.StatusOK)
}

// AddDraftReading appends a reading to the draft plan.
func (a *API) AddDraftReading(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	date := c.FormValue("date")
	content := c.FormValue("content")

	if date == "" || content == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Date and content are required")
	}

	if len(content) > MaxContentLength {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Content exceeds maximum length of %d characters", MaxContentLength))
	}

	title, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}
	newReading := views.ManualReading{
		ID:      strconv.Itoa(len(readings) + 1),
		Date:    date,
		Content: content,
	}
	readings = append(readings, newReading)

	if err := saveDraftData(c, a.Repo, title, readings); err != nil {
		return fmt.Errorf("saving draft: %w", err)
	}

	return render(c, 200, views.ManualPlanForm(title, readings, nil))
}

// GetDraftReading renders one draft reading row.
func (a *API) GetDraftReading(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id := c.Param("id")
	_, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}

	for _, r := range readings {
		if r.ID == id {
			return render(c, 200, views.ManualReadingRow(r))
		}
	}
	return echo.NewHTTPError(http.StatusNotFound, "Reading not found")
}

// GetDraftReadingEdit renders one draft reading row in edit mode.
func (a *API) GetDraftReadingEdit(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id := c.Param("id")
	_, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}

	for _, r := range readings {
		if r.ID == id {
			return render(c, 200, views.ManualReadingRowEdit(r))
		}
	}
	return echo.NewHTTPError(http.StatusNotFound, "Reading not found")
}

// UpdateDraftReading updates one draft reading.
func (a *API) UpdateDraftReading(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id := c.Param("id")
	date := c.FormValue("date")
	content := c.FormValue("content")

	if date == "" || content == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Date and content are required")
	}

	if len(content) > MaxContentLength {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Content exceeds maximum length of %d characters", MaxContentLength))
	}

	title, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}

	var updated *views.ManualReading
	for i, r := range readings {
		if r.ID == id {
			readings[i].Date = date
			readings[i].Content = content
			updated = &readings[i]
			break
		}
	}

	if updated == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Reading not found")
	}

	if err := saveDraftData(c, a.Repo, title, readings); err != nil {
		return fmt.Errorf("saving draft: %w", err)
	}

	return render(c, 200, views.ManualReadingRow(*updated))
}

// DeleteDraftReading removes one reading from the draft plan.
func (a *API) DeleteDraftReading(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id := c.Param("id")
	title, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return fmt.Errorf("loading draft: %w", err)
	}

	newReadings := make([]views.ManualReading, 0, len(readings))
	for _, r := range readings {
		if r.ID != id {
			newReadings = append(newReadings, r)
		}
	}

	if err := saveDraftData(c, a.Repo, title, newReadings); err != nil {
		return fmt.Errorf("saving draft: %w", err)
	}

	return render(c, 200, views.ManualPlanForm(title, newReadings, nil))
}

// DeleteDraft clears the draft plan.
func (a *API) DeleteDraft(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	if err := clearDraftData(c, a.Repo); err != nil {
		return fmt.Errorf("clearing draft: %w", err)
	}
	return mutationRedirect(c, "/plans")
}

// CreateManualPlan creates a plan from the submitted readings.
func (a *API) CreateManualPlan(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	// Get title from form
	title := c.FormValue("title")

	// Get readings from JSON (React form submission)
	readingsJSON := c.FormValue("readingsJSON")
	var formReadings []struct {
		ID      string `json:"id"`
		Date    string `json:"date"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(readingsJSON), &formReadings); err != nil {
		return render(c, 422, views.ManualPlanPage(a.page(), &user, title, nil, errors.New("invalid readings data")))
	}

	// Convert to ManualReading for error display
	draftReadings := make([]views.ManualReading, len(formReadings))
	for i, r := range formReadings {
		draftReadings[i] = views.ManualReading{ID: r.ID, Date: r.Date, Content: r.Content}
	}

	if title == "" {
		return render(c, 422, views.ManualPlanPage(a.page(), &user, title, draftReadings, errors.New("plan title is required")))
	}

	if csvservice.IsFormulaInjection(title) {
		return render(c, 422, views.ManualPlanPage(a.page(), &user, title, draftReadings, errors.New("title cannot start with formula characters (=, +, -, @)")))
	}

	if len(formReadings) == 0 {
		return render(c, 422, views.ManualPlanPage(a.page(), &user, title, draftReadings, errors.New("at least one reading is required")))
	}

	readings := make([]model.Reading, 0, len(formReadings))
	for _, mr := range formReadings {
		parsedDate, dateType, parseErr := csvservice.ParseDate(mr.Date)
		if parseErr != nil {
			return render(c, 422, views.ManualPlanPage(a.page(), &user, title, draftReadings, fmt.Errorf("invalid date: %s: %w", mr.Date, parseErr)))
		}
		readings = append(readings, model.Reading{
			Date:     parsedDate,
			DateType: dateType,
			Content:  mr.Content,
			Status:   model.StatusPending,
		})
	}

	plan := model.Plan{
		Title:  title,
		UserID: user.ID,
		Status: "active",
	}

	if txErr := a.Repo.CreatePlan(c.Request().Context(), &plan, readings); txErr != nil {
		return render(c, 422, views.ManualPlanPage(a.page(), &user, title, draftReadings, fmt.Errorf("creating plan: %w", txErr)))
	}

	return c.Redirect(http.StatusFound, "/plans")
}

// CreatePlan creates a plan from an uploaded CSV, parsed in the background.
func (a *API) CreatePlan(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	title := c.FormValue("title")
	if title == "" {
		return render(c, 422, views.CreatePlanFormError(errors.New("plan title is required")))
	}
	if len(title) > MaxTitleLength {
		return render(c, 422, views.CreatePlanFormError(fmt.Errorf("plan title must be less than %d characters", MaxTitleLength)))
	}
	if csvservice.IsFormulaInjection(title) {
		return render(c, 422, views.CreatePlanFormError(errors.New("title cannot start with formula characters (=, +, -, @)")))
	}

	file, err := c.FormFile("csv")
	if err != nil {
		return render(c, 422, views.CreatePlanFormError(errors.New("CSV file is required")))
	}

	if file.Size > MaxCSVFileSize {
		return render(c, 422, views.CreatePlanFormError(errors.New("CSV file must be less than 10MB")))
	}

	contentType := file.Header.Get("Content-Type")
	validCSVTypes := map[string]bool{
		"text/csv":                 true,
		"application/csv":          true,
		"text/plain":               true,
		"application/vnd.ms-excel": true,
		"application/octet-stream": true,
		"":                         true, // Allow empty content-type from multipart forms
	}
	if !validCSVTypes[contentType] {
		return render(c, 422, views.CreatePlanFormError(errors.New("invalid file type: must be a CSV file")))
	}

	src, err := file.Open()
	if err != nil {
		return render(c, 422, views.CreatePlanFormError(fmt.Errorf("opening file: %w", err)))
	}
	defer func() { _ = src.Close() }()

	// Create a temp file to store the CSV
	tempFile, err := afero.TempFile(a.FS, "", "plan-upload-*.csv")
	if err != nil {
		return render(c, 422, views.CreatePlanFormError(fmt.Errorf("creating temp file: %w", err)))
	}
	tempPath := tempFile.Name()
	// We don't defer a.FS.Remove here because the goroutine needs it.
	// The goroutine is responsible for cleanup.

	if _, err := io.Copy(tempFile, src); err != nil {
		_ = tempFile.Close()
		_ = a.FS.Remove(tempPath)
		return render(c, 422, views.CreatePlanFormError(fmt.Errorf("saving CSV: %w", err)))
	}
	_ = tempFile.Close()

	// Create plan immediately in processing state
	plan := model.Plan{
		Title:  title,
		UserID: user.ID,
		Status: "processing",
	}

	if err := a.Repo.CreatePlan(c.Request().Context(), &plan, nil); err != nil {
		_ = a.FS.Remove(tempPath)
		return render(c, 422, views.CreatePlanFormError(fmt.Errorf("creating plan record: %w", err)))
	}

	// Process CSV in background; the server waits for it on shutdown.
	a.Jobs.Go(func(ctx context.Context) { a.importPlanCSV(ctx, plan.ID, tempPath) })

	return c.Redirect(http.StatusFound, "/plans")
}

// importPlanCSV parses the uploaded CSV at filePath into the processing plan
// planID, marking it active or failed, and removes the file. If ctx ends
// first, the plan is marked failed so it does not stay processing.
func (a *API) importPlanCSV(ctx context.Context, planID uint, filePath string) {
	fail := func(message string) {
		// The server closes the database only after its jobs return, so the
		// failure can still be written after shutdown has begun.
		if err := a.Repo.FailPlanImport(context.WithoutCancel(ctx), planID, message); err != nil {
			a.Logger.ErrorContext(ctx, "marking plan import failed", "planId", planID, "error", err)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			fail(fmt.Sprintf("Panic during processing: %v", r))
		}
		_ = a.FS.Remove(filePath)
	}()

	f, err := a.FS.Open(filePath)
	if err != nil {
		fail(fmt.Sprintf("Failed to open CSV file: %v", err))
		return
	}
	defer func() { _ = f.Close() }()

	readings, err := csvservice.ParseCSV(f)
	if err != nil {
		fail(fmt.Sprintf("Failed to parse CSV: %v", err))
		return
	}

	if ctx.Err() != nil {
		fail("Import interrupted by server shutdown; please upload the CSV again")
		return
	}

	if err := a.Repo.FinishPlanImport(ctx, planID, readings); err != nil {
		fail(fmt.Sprintf("Failed to save readings: %v", err))
	}
}

// RenamePlan changes a plan's title.
func (a *API) RenamePlan(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid plan ID")
	}

	ctx := c.Request().Context()
	if _, err := a.Repo.PlanForUser(ctx, user.ID, uint(id)); err != nil {
		return planLookupError(err)
	}

	newTitle := c.FormValue("title")
	if newTitle == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Title is required")
	}
	if len(newTitle) > MaxTitleLength {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Title must be less than %d characters", MaxTitleLength))
	}
	if csvservice.IsFormulaInjection(newTitle) {
		return echo.NewHTTPError(http.StatusBadRequest, "Title cannot start with formula characters (=, +, -, @)")
	}

	if err := a.Repo.RenamePlan(ctx, user.ID, uint(id), newTitle); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return planLookupError(err)
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update plan").Wrap(err)
	}

	return c.Redirect(http.StatusFound, "/plans")
}

// DeletePlan deletes a plan.
func (a *API) DeletePlan(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid plan ID")
	}

	if err := a.Repo.DeletePlan(c.Request().Context(), user.ID, uint(id)); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return planLookupError(err)
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete plan").Wrap(err)
	}

	return mutationRedirect(c, "/plans")
}

// EditPlanForm renders the plan edit form.
func (a *API) EditPlanForm(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid plan ID")
	}

	plan, err := a.Repo.PlanWithReadings(c.Request().Context(), user.ID, uint(id))
	if err != nil {
		return planLookupError(err)
	}

	return render(c, 200, views.EditPlanPage(a.page(), &user, plan, nil))
}

// EditPlan saves a plan's title and readings.
func (a *API) EditPlan(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid plan ID")
	}

	ctx := c.Request().Context()
	plan, err := a.Repo.PlanWithReadings(ctx, user.ID, uint(id))
	if err != nil {
		return planLookupError(err)
	}

	title := c.FormValue("title")
	if title == "" {
		return render(c, 422, views.EditPlanPage(a.page(), &user, plan, errors.New("plan title is required")))
	}
	if csvservice.IsFormulaInjection(title) {
		return render(c, 422, views.EditPlanPage(a.page(), &user, plan, errors.New("title cannot start with formula characters (=, +, -, @)")))
	}

	plan.Title = title

	readingsJSON := c.FormValue("readingsJSON")
	var formReadings []struct {
		ID      string `json:"id"`
		Date    string `json:"date"`
		Content string `json:"content"`
	}
	if jsonErr := json.Unmarshal([]byte(readingsJSON), &formReadings); jsonErr != nil {
		return render(c, 422, views.EditPlanPage(a.page(), &user, plan, errors.New("invalid readings data")))
	}

	edit := repository.PlanEdit{Title: title}
	processedIDs := make(map[uint]bool)
	for _, fr := range formReadings {
		parsedDate, dateType, parseErr := csvservice.ParseDate(fr.Date)
		if parseErr != nil {
			err = fmt.Errorf("invalid date: %s: %w", fr.Date, parseErr)
			break
		}

		// Try to parse ID as uint to check if it's an existing reading
		readingID, parseIDErr := strconv.ParseUint(fr.ID, 10, 32)
		var existingReading *model.Reading

		// If ID is valid uint, check if it belongs to this plan
		if parseIDErr == nil {
			for i := range plan.Readings {
				if plan.Readings[i].ID == uint(readingID) {
					existingReading = &plan.Readings[i]
					break
				}
			}
		}

		if existingReading != nil {
			existingReading.Date = parsedDate
			existingReading.DateType = dateType
			existingReading.Content = fr.Content
			edit.Update = append(edit.Update, *existingReading)
			processedIDs[existingReading.ID] = true
		} else {
			edit.Create = append(edit.Create, model.Reading{
				Date:     parsedDate,
				DateType: dateType,
				Content:  fr.Content,
				Status:   model.StatusPending,
			})
		}
	}

	if err == nil {
		// Delete readings that were not in the form data
		for _, r := range plan.Readings {
			if !processedIDs[r.ID] {
				edit.Delete = append(edit.Delete, r.ID)
			}
		}
		err = a.Repo.EditPlan(ctx, plan.ID, edit)
	}

	if err != nil {
		return render(c, 422, views.EditPlanPage(a.page(), &user, plan, fmt.Errorf("updating plan: %w", err)))
	}

	return c.Redirect(http.StatusFound, "/plans")
}

// APIPlanStatus returns a plan's status as JSON; React polls it.
func (a *API) APIPlanStatus(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid plan ID")
	}

	plan, err := a.Repo.PlanForUser(c.Request().Context(), user.ID, uint(id))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return echo.NewHTTPError(http.StatusNotFound, "plan not found")
		}
		return fmt.Errorf("loading plan status: %w", err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": plan.Status})
}

// APISaveDraft saves the draft plan sent by the React PlanEditor.
func (a *API) APISaveDraft(c *echo.Context) error {
	_, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var body struct {
		Title    string `json:"title"`
		Readings []struct {
			Date    string `json:"date"`
			Content string `json:"content"`
		} `json:"readings"`
	}

	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	title, readings, err := getDraftData(c, a.Repo)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get draft").Wrap(err)
	}

	// Update title if provided
	if body.Title != "" {
		if len(body.Title) > MaxTitleLength {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("title exceeds maximum length of %d characters", MaxTitleLength))
		}
		if csvservice.IsFormulaInjection(body.Title) {
			return echo.NewHTTPError(http.StatusBadRequest, "title cannot start with formula characters")
		}
		title = body.Title
	}

	// Update readings if provided
	if body.Readings != nil {
		readings = make([]views.ManualReading, len(body.Readings))
		for i, r := range body.Readings {
			if len(r.Content) > MaxContentLength {
				return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("reading content exceeds maximum length of %d characters", MaxContentLength))
			}
			readings[i] = views.ManualReading{
				ID:      strconv.Itoa(i + 1),
				Date:    r.Date,
				Content: r.Content,
			}
		}
	}

	if err := saveDraftData(c, a.Repo, title, readings); err != nil {
		if errors.Is(err, errDraftTooLarge) {
			return err
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save draft").Wrap(err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// DeleteReading deletes one reading from a plan.
func (a *API) DeleteReading(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid plan ID")
	}

	readingID, err := strconv.ParseUint(c.Param("reading_id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid reading ID")
	}

	ctx := c.Request().Context()
	if _, err := a.Repo.PlanForUser(ctx, user.ID, uint(planID)); err != nil {
		return planLookupError(err)
	}

	if err := a.Repo.DeleteReading(ctx, uint(planID), uint(readingID)); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return echo.NewHTTPError(http.StatusNotFound, "Reading not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete reading").Wrap(err)
	}

	return c.NoContent(http.StatusOK)
}

// planLookupError maps a failed plan lookup to its response.
func planLookupError(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, "Plan not found")
	}
	return fmt.Errorf("loading plan: %w", err)
}
