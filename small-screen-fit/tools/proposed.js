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

// Mock of C9's short visible labels on the Types tabs (the real change adds them in TabButton).
(() => {
    if (!document.querySelector('[data-testid=pokedex-mobile-clamshell]')) return;
    const short = {'Type Summary': 'Summary', 'Type Matchups': 'Matchups', 'Effectiveness Matrix': 'Matrix'};
    for (const b of document.querySelectorAll('[data-testid=tab-button-mobile-touch-bar] > button')) {
        const text = short[b.getAttribute('aria-label')];
        if (!text || b.querySelector('[data-testid=tab-short-label]')) continue;
        const span = document.createElement('span');
        span.dataset.testid = 'tab-short-label';
        span.textContent = text;
        span.style.cssText = 'font: 700 12px/1 "Source Code Pro", monospace; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap';
        b.append(span);
    }
})();
