// video-js-loader.js — fetch Video.js and its stylesheet the first time a
// stream is about to play, and reuse the same promise afterwards.
(function () {
    let promise = null;

    function load() {
        if (promise) return promise;

        promise = new Promise(function (resolve, reject) {
            if (window.videojs) {
                resolve(window.videojs);
                return;
            }

            const root = document.querySelector("[data-video-js-src]");
            const src = root && root.dataset.videoJsSrc;
            const css = root && root.dataset.videoJsCss;

            if (!src) {
                reject(new Error("Video.js asset URLs missing"));
                return;
            }

            let settled = false;
            const timer = setTimeout(function () {
                if (settled) return;
                settled = true;
                script.remove();
                reject(new Error("Video.js load timed out"));
            }, 15000);

            function finish(err) {
                if (settled) return;
                settled = true;
                clearTimeout(timer);
                if (err) {
                    reject(err);
                } else if (window.videojs) {
                    resolve(window.videojs);
                } else {
                    reject(new Error("Video.js did not initialise"));
                }
            }

            if (css && !document.querySelector("link[data-isley-videojs-css]")) {
                const link = document.createElement("link");
                link.rel = "stylesheet";
                link.href = css;
                link.dataset.isleyVideojsCss = "";
                document.head.appendChild(link);
            }

            const script = document.createElement("script");
            script.src = src;
            script.async = true;
            script.dataset.isleyVideojs = "";
            script.addEventListener("load", function () { finish(); });
            script.addEventListener("error", function () {
                script.remove();
                finish(new Error("Video.js failed to load"));
            });
            document.head.appendChild(script);
        });

        // A failed attempt should be retryable; a successful one stays cached.
        promise.catch(function () { promise = null; });
        return promise;
    }

    window.IsleyVideoJs = { load: load };
})();
