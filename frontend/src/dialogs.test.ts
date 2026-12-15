import {beforeEach, describe, expect, it, vi} from 'vitest';
import {initDialogs} from './dialogs';

describe('initDialogs', () => {
  beforeEach(() => {
    document.body.innerHTML = `
      <button data-dialog-open="d1"><svg><path></path></svg> Delete</button>
      <button data-dialog-open="missing">Nothing</button>
      <button id="plain">Plain</button>
      <dialog id="d1"></dialog>`;
  });

  it('opens the dialog a trigger names, also from a click on its icon', () => {
    initDialogs(document);
    const dialog = document.getElementById('d1') as HTMLDialogElement;
    const showModal = vi.spyOn(dialog, 'showModal').mockImplementation(() => {
      dialog.open = true;
    });

    document
      .querySelector('path')
      ?.dispatchEvent(new MouseEvent('click', {bubbles: true}));

    expect(showModal).toHaveBeenCalledOnce();
  });

  it('ignores triggers without a dialog and other clicks', () => {
    initDialogs(document);
    const dialog = document.getElementById('d1') as HTMLDialogElement;
    const showModal = vi.spyOn(dialog, 'showModal');

    for (const sel of ['[data-dialog-open=missing]', '#plain']) {
      document.querySelector<HTMLElement>(sel)?.click();
    }

    expect(showModal).not.toHaveBeenCalled();
  });
});
