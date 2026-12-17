// Mock of C7 for screenshots: a copy of the status LCD in the mobile header row.
(() => {
    if (document.querySelector('[data-testid=mobile-status]')) return;
    const header = document.querySelector('[data-testid=pokedex-chassis]')?.firstElementChild;
    const leftGroup = header?.firstElementChild;
    const status = document.querySelector('[data-testid=left-hardware-controls] [role=status]');
    if (!document.querySelector('[data-testid=pokedex-mobile-clamshell]') || !leftGroup || !status) return;
    const copy = status.cloneNode(true);
    copy.dataset.testid = 'mobile-status';
    copy.removeAttribute('role');
    leftGroup.after(copy);
})();
