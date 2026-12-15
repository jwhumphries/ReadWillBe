// Opens <dialog id="x"> for any [data-dialog-open="x"] button.
export function initDialogs(doc: Document) {
  doc.addEventListener('click', event => {
    if (!(event.target instanceof Element)) return;
    const trigger = event.target.closest('[data-dialog-open]');
    if (!trigger) return;
    const dialog = doc.getElementById(
      trigger.getAttribute('data-dialog-open') ?? '',
    );
    if (dialog instanceof HTMLDialogElement) dialog.showModal();
  });
}
