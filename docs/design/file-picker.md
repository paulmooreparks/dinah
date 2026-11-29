# Shared file picker

The picker provides Open, Save As and location-selection modes in one dialog. Callers select location mode with `mode: 'location'` and supply nonempty `title` and `okLabel` values, a starting parent in `start`, and the existing asynchronous `saveKind(parent)` eligibility gate. Location mode requires those labels and the gate; it rejects an incomplete request before opening a dialog.

```javascript
const choice = await pick({
  mode: 'location',
  title: 'Choose Parent',
  okLabel: 'Use This Page',
  start: currentParentPath,
  saveKind: eligibleParent
});
if (choice) useSelectedParent(choice.dir);
```

The eligibility gate returns a promise of `{ kind: 'file' }` for an allowed parent, or `{ why: 'This parent does not allow a new child.' }` for a parent that cannot be chosen. The gate remains responsible for the caller's eligibility policy. An absent or empty `kind` refuses the parent. A rejection also refuses it and shows the reason. A newer navigation supersedes an older eligibility answer.

Location mode confirms the parent currently displayed, regardless of which file row has focus. Files remain visible for context, but opening one by mouse, keyboard or menu cannot return it. Opening a parent navigates into it. The confirmation button stays disabled while eligibility is pending or refused, and the existing not-allowed mark accompanies the neutral reason. Confirmation calls the gate again. If eligibility was revoked, or navigation changed the parent during that call, the picker stays open and returns no selection.

A confirmed location resolves to `{ dir }`, containing the selected parent node and its existing resource reference. Cancellation resolves to `false`. Location mode never calls `commit`, and it ignores file-name suggestions, extension filters and file-acceptance flags. It creates, renames, saves and uploads nothing. The caller performs any later operation separately and must revalidate the resource reference at that boundary.

Location mode has no File Name field, computer button, New Folder command, Rename command or other resource-writing action. Its menus retain navigation, Copy Path, Copy Link where available, Show in Folder where available, and Refresh. It uses the normal dialog's remembered size and tree width without writing new size preferences. The toolbar reserves the removed button's space, and the old name-field area holds the eligibility reason without moving the browser. The dialog and browser bounds match the normal mode for the same saved size, theme and viewport.

Open and Save As retain their existing callback contract. Their `commit(choice)` callback receives the chosen file, external path or save destination. They resolve to `true` after a successful callback and to `false` after cancellation. A callback result of `false` keeps the dialog open; a rejected callback displays its error there.
