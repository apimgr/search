(function() {
    'use strict';

    var mount = document.getElementById('swagger-ui');
    if (!mount || typeof window.SwaggerUIBundle !== 'function') return;

    window.ui = window.SwaggerUIBundle({
        url: mount.dataset.specUrl,
        dom_id: '#swagger-ui',
        deepLinking: true,
        displayRequestDuration: true,
        persistAuthorization: false,
        validatorUrl: null,
        withCredentials: false,
        presets: [window.SwaggerUIBundle.presets.apis, window.SwaggerUIStandalonePreset],
        layout: 'StandaloneLayout'
    });

    function prepareSwaggerControls() {
        var field = mount.querySelector('.download-url-input');
        if (field) field.setAttribute('aria-label', mount.dataset.downloadUrlLabel);
        var server = mount.querySelector('.servers select');
        if (server) server.setAttribute('aria-label', mount.dataset.serverSelectLabel);

        mount.querySelectorAll('.opblock-summary-control a.nostyle[href]').forEach(function(link) {
            link.removeAttribute('href');
            link.removeAttribute('tabindex');
            link.removeAttribute('role');
            link.setAttribute('role', 'presentation');
        });
    }

    prepareSwaggerControls();
    var observer = new MutationObserver(function() {
        prepareSwaggerControls();
    });
    observer.observe(mount, { childList: true, subtree: true });
})();
