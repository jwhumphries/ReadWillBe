package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"
	"gorm.io/gorm"

	"readwillbe/internal/config"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
	csvservice "readwillbe/internal/service/csv"
	"readwillbe/internal/views"
)

// Upload and field limits for plans.
const (
	MaxCSVFileSize   = 10 * 1024 * 1024 // 10MB
	MaxTitleLength   = 500
	MaxContentLength = 2000
)

// PlansListHandler renders the user's plans, split into in progress and completed.
func PlansListHandler(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		var plans []model.Plan
		db.WithContext(c.Request().Context()).Preload("Readings").Where("user_id = ?", user.ID).Order("title ASC").Find(&plans)

		// Separate into in-progress and completed plans
		var inProgressPlans, completedPlans []model.Plan
		for _, plan := range plans {
			if plan.IsComplete() {
				completedPlans = append(completedPlans, plan)
			} else {
				inProgressPlans = append(inProgressPlans, plan)
			}
		}

		return render(c, 200, views.PlansList(cfg, &user, inProgressPlans, completedPlans))
	}
}

// CreatePlanForm renders the CSV plan upload form.
func CreatePlanForm(cfg config.Config, _ *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		return render(c, 200, views.CreatePlanForm(cfg, &user, nil))
	}
}

// maxDraftBytes caps the encoded draft stored on a session row.
const maxDraftBytes = 1 << 20

var errDraftTooLarge = echo.NewHTTPError(http.StatusRequestEntityTooLarge, "draft plan is too large")

// draftData is the in-progress manual plan kept on the session row.
type draftData struct {
	Title    string
	Readings []views.ManualReading
}

func getDraftData(c *echo.Context, db *gorm.DB) (string, []views.ManualReading, error) {
	sess, ok := mw.GetSession(c)
	if !ok {
		return "", nil, errors.New("no session")
	}
	raw, err := repository.GetSessionDraft(db.WithContext(c.Request().Context()), sess.ID)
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

func saveDraftData(c *echo.Context, db *gorm.DB, title string, readings []views.ManualReading) error {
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
	if err := repository.SaveSessionDraft(db.WithContext(c.Request().Context()), sess.ID, string(data)); err != nil {
		c.Logger().Error("saving draft", "error", err)
		return err
	}
	c.Logger().Debug("saved draft", "title", title, "readings", len(readings))
	return nil
}

func clearDraftData(c *echo.Context, db *gorm.DB) error {
	sess, ok := mw.GetSession(c)
	if !ok {
		return errors.New("no session")
	}
	if err := repository.SaveSessionDraft(db.WithContext(c.Request().Context()), sess.ID, ""); err != nil {
		return err
	}
	return nil
}

// ManualPlanForm renders the manual plan form with the session's draft.
func ManualPlanForm(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		title, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}
		return render(c, 200, views.ManualPlanCreate(cfg, &user, title, readings, nil))
	}
}

// UpdateDraftTitle saves the draft plan's title.
func UpdateDraftTitle(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		title := c.FormValue("title")
		if len(title) > MaxTitleLength {
			return c.String(http.StatusBadRequest, fmt.Sprintf("Title exceeds maximum length of %d characters", MaxTitleLength))
		}
		if title != "" && csvservice.IsFormulaInjection(title) {
			return c.String(http.StatusBadRequest, "Title cannot start with formula characters (=, +, -, @)")
		}

		_, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}
		if err := saveDraftData(c, db, title, readings); err != nil {
			return fmt.Errorf("saving draft: %w", err)
		}
		return c.NoContent(http.StatusOK)
	}
}

// AddDraftReading appends a reading to the draft plan.
func AddDraftReading(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		date := c.FormValue("date")
		content := c.FormValue("content")

		if date == "" || content == "" {
			return c.NoContent(http.StatusBadRequest)
		}

		if len(content) > MaxContentLength {
			return c.String(http.StatusBadRequest, fmt.Sprintf("Content exceeds maximum length of %d characters", MaxContentLength))
		}

		title, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}
		newReading := views.ManualReading{
			ID:      strconv.Itoa(len(readings) + 1),
			Date:    date,
			Content: content,
		}
		readings = append(readings, newReading)

		if err := saveDraftData(c, db, title, readings); err != nil {
			return fmt.Errorf("saving draft: %w", err)
		}

		return render(c, 200, views.ManualPlanForm(title, readings, nil))
	}
}

// GetDraftReading renders one draft reading row.
func GetDraftReading(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		id := c.Param("id")
		_, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}

		for _, r := range readings {
			if r.ID == id {
				return render(c, 200, views.ManualReadingRow(r))
			}
		}
		return c.NoContent(http.StatusNotFound)
	}
}

// GetDraftReadingEdit renders one draft reading row in edit mode.
func GetDraftReadingEdit(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		id := c.Param("id")
		_, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}

		for _, r := range readings {
			if r.ID == id {
				return render(c, 200, views.ManualReadingRowEdit(r))
			}
		}
		return c.NoContent(http.StatusNotFound)
	}
}

// UpdateDraftReading updates one draft reading.
func UpdateDraftReading(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		id := c.Param("id")
		date := c.FormValue("date")
		content := c.FormValue("content")

		if date == "" || content == "" {
			return c.NoContent(http.StatusBadRequest)
		}

		if len(content) > MaxContentLength {
			return c.String(http.StatusBadRequest, fmt.Sprintf("Content exceeds maximum length of %d characters", MaxContentLength))
		}

		title, readings, err := getDraftData(c, db)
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
			return c.NoContent(http.StatusNotFound)
		}

		if err := saveDraftData(c, db, title, readings); err != nil {
			return fmt.Errorf("saving draft: %w", err)
		}

		return render(c, 200, views.ManualReadingRow(*updated))
	}
}

// DeleteDraftReading removes one reading from the draft plan.
func DeleteDraftReading(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		id := c.Param("id")
		title, readings, err := getDraftData(c, db)
		if err != nil {
			return fmt.Errorf("loading draft: %w", err)
		}

		newReadings := make([]views.ManualReading, 0, len(readings))
		for _, r := range readings {
			if r.ID != id {
				newReadings = append(newReadings, r)
			}
		}

		if err := saveDraftData(c, db, title, newReadings); err != nil {
			return fmt.Errorf("saving draft: %w", err)
		}

		return render(c, 200, views.ManualPlanForm(title, newReadings, nil))
	}
}

// DeleteDraft clears the draft plan.
func DeleteDraft(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		if err := clearDraftData(c, db); err != nil {
			return fmt.Errorf("clearing draft: %w", err)
		}
		return mutationRedirect(c, "/plans")
	}
}

// CreateManualPlan creates a plan from the submitted readings.
func CreateManualPlan(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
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
			return render(c, 422, views.ManualPlanCreate(cfg, &user, title, nil, errors.New("invalid readings data")))
		}

		// Convert to ManualReading for error display
		draftReadings := make([]views.ManualReading, len(formReadings))
		for i, r := range formReadings {
			draftReadings[i] = views.ManualReading{ID: r.ID, Date: r.Date, Content: r.Content}
		}

		if title == "" {
			return render(c, 422, views.ManualPlanCreate(cfg, &user, title, draftReadings, errors.New("plan title is required")))
		}

		if csvservice.IsFormulaInjection(title) {
			return render(c, 422, views.ManualPlanCreate(cfg, &user, title, draftReadings, errors.New("title cannot start with formula characters (=, +, -, @)")))
		}

		if len(formReadings) == 0 {
			return render(c, 422, views.ManualPlanCreate(cfg, &user, title, draftReadings, errors.New("at least one reading is required")))
		}

		readings := make([]model.Reading, 0, len(formReadings))
		for _, mr := range formReadings {
			parsedDate, dateType, parseErr := csvservice.ParseDate(mr.Date)
			if parseErr != nil {
				return render(c, 422, views.ManualPlanCreate(cfg, &user, title, draftReadings, fmt.Errorf("invalid date: %s: %w", mr.Date, parseErr)))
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

		txErr := db.WithContext(c.Request().Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&plan).Error; err != nil {
				return err
			}

			for i := range readings {
				readings[i].PlanID = plan.ID
			}

			if err := tx.Create(&readings).Error; err != nil {
				return err
			}

			return nil
		})

		if txErr != nil {
			return render(c, 422, views.ManualPlanCreate(cfg, &user, title, draftReadings, fmt.Errorf("creating plan: %w", txErr)))
		}

		return c.Redirect(http.StatusFound, "/plans")
	}
}

// CreatePlan creates a plan from an uploaded CSV, parsed in the background.
func CreatePlan(fs afero.Fs, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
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
		tempFile, err := afero.TempFile(fs, "", "plan-upload-*.csv")
		if err != nil {
			return render(c, 422, views.CreatePlanFormError(fmt.Errorf("creating temp file: %w", err)))
		}
		tempPath := tempFile.Name()
		// We don't defer fs.Remove here because the goroutine needs it.
		// The goroutine is responsible for cleanup.

		if _, err := io.Copy(tempFile, src); err != nil {
			_ = tempFile.Close()
			_ = fs.Remove(tempPath)
			return render(c, 422, views.CreatePlanFormError(fmt.Errorf("saving CSV: %w", err)))
		}
		_ = tempFile.Close()

		// Create plan immediately in processing state
		plan := model.Plan{
			Title:  title,
			UserID: user.ID,
			Status: "processing",
		}

		if err := db.WithContext(c.Request().Context()).Create(&plan).Error; err != nil {
			_ = fs.Remove(tempPath)
			return render(c, 422, views.CreatePlanFormError(fmt.Errorf("creating plan record: %w", err)))
		}

		// Process CSV in background
		go func(p model.Plan, filePath string, fileSys afero.Fs, d *gorm.DB) {
			defer func() {
				if r := recover(); r != nil {
					p.Status = "failed"
					p.ErrorMessage = fmt.Sprintf("Panic during processing: %v", r)
					d.Save(&p)
				}
				_ = fileSys.Remove(filePath)
			}()

			f, err := fileSys.Open(filePath)
			if err != nil {
				p.Status = "failed"
				p.ErrorMessage = fmt.Sprintf("Failed to open CSV file: %v", err)
				d.Save(&p)
				return
			}
			defer func() { _ = f.Close() }()

			readings, err := csvservice.ParseCSV(f)
			if err != nil {
				p.Status = "failed"
				p.ErrorMessage = fmt.Sprintf("Failed to parse CSV: %v", err)
				d.Save(&p)
				return
			}

			err = d.Transaction(func(tx *gorm.DB) error {
				for i := range readings {
					readings[i].PlanID = p.ID
				}
				if txErr := tx.Create(&readings).Error; txErr != nil {
					return txErr
				}
				p.Status = "active"
				if txErr := tx.Save(&p).Error; txErr != nil {
					return txErr
				}
				return nil
			})

			if err != nil {
				p.Status = "failed"
				p.ErrorMessage = fmt.Sprintf("Failed to save readings: %v", err)
				d.Save(&p)
			}
		}(plan, tempPath, fs, db)

		return c.Redirect(http.StatusFound, "/plans")
	}
}

// RenamePlan changes a plan's title.
func RenamePlan(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid plan ID")
		}

		var plan model.Plan
		if err := db.WithContext(c.Request().Context()).First(&plan, "id = ? AND user_id = ?", id, user.ID).Error; err != nil {
			return c.String(http.StatusNotFound, "Plan not found")
		}

		newTitle := c.FormValue("title")
		if newTitle == "" {
			return c.String(http.StatusBadRequest, "Title is required")
		}
		if len(newTitle) > MaxTitleLength {
			return c.String(http.StatusBadRequest, fmt.Sprintf("Title must be less than %d characters", MaxTitleLength))
		}
		if csvservice.IsFormulaInjection(newTitle) {
			return c.String(http.StatusBadRequest, "Title cannot start with formula characters (=, +, -, @)")
		}

		plan.Title = newTitle
		if err := db.WithContext(c.Request().Context()).Save(&plan).Error; err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update plan").Wrap(err)
		}

		return c.Redirect(http.StatusFound, "/plans")
	}
}

// DeletePlan deletes a plan.
func DeletePlan(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid plan ID")
		}

		var plan model.Plan
		if err := db.WithContext(c.Request().Context()).First(&plan, "id = ? AND user_id = ?", id, user.ID).Error; err != nil {
			return c.String(http.StatusNotFound, "Plan not found")
		}

		if err := db.WithContext(c.Request().Context()).Delete(&plan).Error; err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete plan").Wrap(err)
		}

		return mutationRedirect(c, "/plans")
	}
}

// EditPlanForm renders the plan edit form.
func EditPlanForm(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid plan ID")
		}

		var plan model.Plan
		if err := db.WithContext(c.Request().Context()).Preload("Readings").First(&plan, "id = ? AND user_id = ?", id, user.ID).Error; err != nil {
			return c.String(http.StatusNotFound, "Plan not found")
		}

		return render(c, 200, views.EditPlan(cfg, &user, plan, nil))
	}
}

// EditPlan saves a plan's title and readings.
func EditPlan(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid plan ID")
		}

		var plan model.Plan
		if dbErr := db.WithContext(c.Request().Context()).Preload("Readings").First(&plan, "id = ? AND user_id = ?", id, user.ID).Error; dbErr != nil {
			return c.String(http.StatusNotFound, "Plan not found")
		}

		title := c.FormValue("title")
		if title == "" {
			return render(c, 422, views.EditPlan(cfg, &user, plan, errors.New("plan title is required")))
		}
		if csvservice.IsFormulaInjection(title) {
			return render(c, 422, views.EditPlan(cfg, &user, plan, errors.New("title cannot start with formula characters (=, +, -, @)")))
		}

		plan.Title = title

		readingsJSON := c.FormValue("readingsJSON")
		var formReadings []struct {
			ID      string `json:"id"`
			Date    string `json:"date"`
			Content string `json:"content"`
		}
		if jsonErr := json.Unmarshal([]byte(readingsJSON), &formReadings); jsonErr != nil {
			return render(c, 422, views.EditPlan(cfg, &user, plan, errors.New("invalid readings data")))
		}

		err = db.WithContext(c.Request().Context()).Transaction(func(tx *gorm.DB) error {
			if txErr := tx.Save(&plan).Error; txErr != nil {
				return txErr
			}

			processedIDs := make(map[uint]bool)

			for _, fr := range formReadings {
				parsedDate, dateType, parseErr := csvservice.ParseDate(fr.Date)
				if parseErr != nil {
					return fmt.Errorf("invalid date: %s: %w", fr.Date, parseErr)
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
					// Update existing
					existingReading.Date = parsedDate
					existingReading.DateType = dateType
					existingReading.Content = fr.Content
					if saveErr := tx.Save(existingReading).Error; saveErr != nil {
						return saveErr
					}
					processedIDs[existingReading.ID] = true
				} else {
					// Create new
					newReading := model.Reading{
						PlanID:   plan.ID,
						Date:     parsedDate,
						DateType: dateType,
						Content:  fr.Content,
						Status:   model.StatusPending,
					}
					if createErr := tx.Create(&newReading).Error; createErr != nil {
						return createErr
					}
				}
			}

			// Delete readings that were not in the form data
			for _, r := range plan.Readings {
				if !processedIDs[r.ID] {
					if delErr := tx.Delete(&r).Error; delErr != nil {
						return delErr
					}
				}
			}

			return nil
		})

		if err != nil {
			return render(c, 422, views.EditPlan(cfg, &user, plan, fmt.Errorf("updating plan: %w", err)))
		}

		return c.Redirect(http.StatusFound, "/plans")
	}
}

// APIPlanStatus returns a plan's status as JSON; React polls it.
func APIPlanStatus(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid plan ID"})
		}

		var plan model.Plan
		if err := db.WithContext(c.Request().Context()).First(&plan, "id = ? AND user_id = ?", id, user.ID).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "plan not found"})
		}

		return c.JSON(http.StatusOK, map[string]string{"status": plan.Status})
	}
}

// APISaveDraft saves the draft plan sent by the React PlanEditor.
func APISaveDraft(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		_, ok := mw.GetSessionUser(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		}

		var body struct {
			Title    string `json:"title"`
			Readings []struct {
				Date    string `json:"date"`
				Content string `json:"content"`
			} `json:"readings"`
		}

		if err := c.Bind(&body); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}

		title, readings, err := getDraftData(c, db)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get draft").Wrap(err)
		}

		// Update title if provided
		if body.Title != "" {
			if len(body.Title) > MaxTitleLength {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("title exceeds maximum length of %d characters", MaxTitleLength)})
			}
			if csvservice.IsFormulaInjection(body.Title) {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "title cannot start with formula characters"})
			}
			title = body.Title
		}

		// Update readings if provided
		if body.Readings != nil {
			readings = make([]views.ManualReading, len(body.Readings))
			for i, r := range body.Readings {
				if len(r.Content) > MaxContentLength {
					return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("reading content exceeds maximum length of %d characters", MaxContentLength)})
				}
				readings[i] = views.ManualReading{
					ID:      strconv.Itoa(i + 1),
					Date:    r.Date,
					Content: r.Content,
				}
			}
		}

		if err := saveDraftData(c, db, title, readings); err != nil {
			if errors.Is(err, errDraftTooLarge) {
				return err
			}
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to save draft").Wrap(err)
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

// DeleteReading deletes one reading from a plan.
func DeleteReading(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		planID, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid plan ID")
		}

		readingID, err := strconv.ParseUint(c.Param("reading_id"), 10, 32)
		if err != nil {
			return c.String(http.StatusBadRequest, "Invalid reading ID")
		}

		var plan model.Plan
		if err := db.WithContext(c.Request().Context()).First(&plan, "id = ? AND user_id = ?", planID, user.ID).Error; err != nil {
			return c.String(http.StatusNotFound, "Plan not found")
		}

		var reading model.Reading
		if err := db.WithContext(c.Request().Context()).First(&reading, "id = ? AND plan_id = ?", readingID, planID).Error; err != nil {
			return c.String(http.StatusNotFound, "Reading not found")
		}

		if err := db.WithContext(c.Request().Context()).Delete(&reading).Error; err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete reading").Wrap(err)
		}

		return c.NoContent(http.StatusOK)
	}
}
