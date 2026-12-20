(function () {
  "use strict";

  const BACKENDS = {
    openmeteo: {
      name: "openmeteo",
      label: "Open-Meteo (free, keyless)",
      locationType: "city-or-coords",
      defaultLocation: "40.71,-74.01",
      placeholder: "New York or 40.71,-74.01",
      authType: "optional-key",
      keyFlag: "openmeteo-api-key",
      keyFileFlag: "openmeteo-api-key-file",
      keyPlaceholder: "OPTIONAL_COMMERCIAL_API_KEY",
      keyFilePlaceholder: "/path/to/openmeteo-key.txt",
      langFlag: null,
      link: "https://open-meteo.com/",
      linkLabel: "open-meteo.com",
      note: "Free for non-commercial use with no API key required. Accepts city names (via built-in geocoding) or latitude,longitude coordinates."
    },
    yrno: {
      name: "yrno",
      label: "yrno / MET Norway (free, keyless)",
      locationType: "city-or-coords",
      defaultLocation: "59.91,10.75",
      placeholder: "Oslo or 59.91,10.75",
      authType: "user-agent",
      userAgentFlag: "yrno-user-agent",
      userAgentDefault: "wego CLI, your@email.example",
      langFlag: null,
      link: "https://docs.api.met.no/doc/TermsOfService.html",
      linkLabel: "MET Norway Terms of Service",
      note: "Free and keyless, global coverage. Accepts city names (via built-in geocoding) or latitude,longitude and requires a custom User-Agent."
    },
    smhi: {
      name: "smhi",
      label: "SMHI (free, keyless — Nordics)",
      locationType: "city-or-coords",
      defaultLocation: "59.33,18.07",
      placeholder: "Stockholm or 59.33,18.07",
      authType: "none",
      langFlag: null,
      link: "https://www.smhi.se/",
      linkLabel: "smhi.se",
      note: "Free and keyless. Covers Sweden and surrounding Nordic areas only; accepts city names (via built-in geocoding) or latitude,longitude coordinates."
    },
    owm: {
      name: "owm",
      label: "OpenWeatherMap (default, free API key)",
      locationType: "city-or-coords",
      defaultLocation: "New York",
      placeholder: "New York or 40.71,-74.01",
      authType: "key",
      keyFlag: "owm-api-key",
      keyFileFlag: "owm-api-key-file",
      keyPlaceholder: "YOUR_OPENWEATHERMAP_API_KEY",
      keyFilePlaceholder: "/path/to/owm-key.txt",
      langFlag: "owm-lang",
      link: "https://home.openweathermap.org/users/sign_up",
      linkLabel: "OpenWeatherMap sign up",
      note: "Default backend. Accepts city names, ZIP codes, or latitude,longitude coordinates. Free API key required."
    },
    weatherapi: {
      name: "weatherapi",
      label: "WeatherAPI (free API key)",
      locationType: "city-or-coords",
      defaultLocation: "London",
      placeholder: "London or 51.51,-0.13",
      authType: "key",
      keyFlag: "weatherapi-api-key",
      keyFileFlag: "weatherapi-api-key-file",
      keyPlaceholder: "YOUR_WEATHERAPI_KEY",
      keyFilePlaceholder: "/path/to/weatherapi-key.txt",
      langFlag: "weatherapi-lang",
      link: "https://www.weatherapi.com/signup.aspx",
      linkLabel: "WeatherAPI sign up",
      note: "Accepts city names or latitude,longitude coordinates. Free API key required."
    },
    pirateweather: {
      name: "pirateweather",
      label: "Pirate Weather (free API key)",
      locationType: "city-or-coords",
      defaultLocation: "40.71,-74.01",
      placeholder: "New York or 40.71,-74.01",
      authType: "key",
      keyFlag: "pirateweather-api-key",
      keyFileFlag: "pirateweather-api-key-file",
      keyPlaceholder: "YOUR_PIRATEWEATHER_API_KEY",
      keyFilePlaceholder: "/path/to/pirateweather-key.txt",
      langFlag: null,
      link: "https://pirateweather.net/getting-started",
      linkLabel: "Pirate Weather getting started",
      note: "Accepts city names (via built-in geocoding) or latitude,longitude coordinates. Free API key required."
    },
    weatherxu: {
      name: "weatherxu",
      label: "WeatherXu (free API key)",
      locationType: "city-or-coords",
      defaultLocation: "21.033333,105.849998",
      placeholder: "Hanoi or 21.033333,105.849998",
      authType: "key",
      keyFlag: "weatherxu-api-key",
      keyFileFlag: "weatherxu-api-key-file",
      keyPlaceholder: "YOUR_WEATHERXU_API_KEY",
      keyFilePlaceholder: "/path/to/weatherxu-key.txt",
      langFlag: null,
      link: "https://weatherxu.com/register",
      linkLabel: "WeatherXu registration",
      note: "Accepts city names (via built-in geocoding) or latitude,longitude coordinates. Free API key required."
    },
    caiyun: {
      name: "caiyun",
      label: "Caiyun (API key — China-focused)",
      locationType: "city-or-coords",
      defaultLocation: "31.23,121.47",
      placeholder: "Shanghai or 31.23,121.47",
      authType: "key",
      keyFlag: "caiyun-api-key",
      keyFileFlag: "caiyun-api-key-file",
      keyPlaceholder: "YOUR_CAIYUN_API_KEY",
      keyFilePlaceholder: "/path/to/caiyun-key.txt",
      langFlag: "caiyun-lang",
      link: "https://caiyunapp.com/",
      linkLabel: "caiyunapp.com",
      note: "China-focused provider accepting city names (via built-in geocoding) or latitude,longitude coordinates and an API key."
    },
    wwo: {
      name: "wwo",
      label: "World Weather Online (paid / legacy)",
      locationType: "city-or-coords",
      defaultLocation: "New York",
      placeholder: "New York",
      authType: "key",
      keyFlag: "wwo-api-key",
      keyFileFlag: "wwo-api-key-file",
      keyPlaceholder: "YOUR_WWO_API_KEY",
      keyFilePlaceholder: "/path/to/wwo-key.txt",
      langFlag: "wwo-lang",
      link: "https://www.worldweatheronline.com/",
      linkLabel: "worldweatheronline.com",
      note: "No longer offers free API keys (see issue #83). Accepts city names or coordinates."
    },
    json: {
      name: "json",
      label: "JSON file (local / offline)",
      locationType: "file",
      defaultLocation: "/path/to/weather.json",
      placeholder: "/path/to/weather.json",
      authType: "none",
      langFlag: null,
      link: null,
      linkLabel: null,
      note: "Reads serialized iface.Data JSON from disk. Pair with --cache-ttl 0 for offline testing or piped workflows."
    }
  };

  /* -------------------- Theme Toggle -------------------- */
  const THEME_STORAGE_KEY = "wego-docs-theme";
  const root = document.documentElement;
  const themeButtons = Array.from(document.querySelectorAll("[data-theme-toggle]"));

  function systemPrefersDark() {
    return window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  }

  function getActiveTheme() {
    const explicit = root.getAttribute("data-theme");
    if (explicit === "dark" || explicit === "light") return explicit;
    return systemPrefersDark() ? "dark" : "light";
  }

  function updateThemeButtons() {
    const dark = getActiveTheme() === "dark";
    themeButtons.forEach((btn) => {
      btn.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
      btn.setAttribute("aria-pressed", dark ? "true" : "false");
      btn.textContent = dark ? "☀ Light" : "☾ Dark";
    });
  }

  function initTheme() {
    let saved = null;
    try {
      saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    } catch (_) {
      saved = null;
    }
    if (saved === "dark" || saved === "light") {
      root.setAttribute("data-theme", saved);
    }
    updateThemeButtons();

    themeButtons.forEach((btn) => {
      btn.addEventListener("click", () => {
        const next = getActiveTheme() === "dark" ? "light" : "dark";
        root.setAttribute("data-theme", next);
        try {
          window.localStorage.setItem(THEME_STORAGE_KEY, next);
        } catch (_) {
          // Ignore storage errors (private mode, disabled storage).
        }
        updateThemeButtons();
      });
    });

    if (window.matchMedia) {
      const mq = window.matchMedia("(prefers-color-scheme: dark)");
      if (mq.addEventListener) {
        mq.addEventListener("change", updateThemeButtons);
      }
    }
  }

  /* -------------------- Mobile Sidebar Drawer -------------------- */
  function initDrawer() {
    const sidebar = document.getElementById("sidebar");
    const overlay = document.getElementById("sidebar-overlay");
    const openBtn = document.getElementById("menu-open");
    const closeBtn = document.getElementById("menu-close");
    if (!sidebar || !overlay || !openBtn) return;

    function setOpen(open) {
      sidebar.classList.toggle("open", open);
      overlay.classList.toggle("open", open);
      openBtn.setAttribute("aria-expanded", open ? "true" : "false");
      document.body.style.overflow = open ? "hidden" : "";
    }

    openBtn.addEventListener("click", () => setOpen(true));
    if (closeBtn) closeBtn.addEventListener("click", () => setOpen(false));
    overlay.addEventListener("click", () => setOpen(false));

    sidebar.querySelectorAll("a[href^='#']").forEach((link) => {
      link.addEventListener("click", () => setOpen(false));
    });

    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && sidebar.classList.contains("open")) {
        setOpen(false);
        openBtn.focus();
      }
    });
  }

  /* -------------------- Scroll Spy -------------------- */
  function initScrollSpy() {
    const links = Array.from(document.querySelectorAll(".sidebar .nav-list a[href^='#']"));
    const sections = links
      .map((link) => document.querySelector(link.getAttribute("href")))
      .filter(Boolean);

    if (!sections.length || !("IntersectionObserver" in window)) return;

    const byId = new Map();
    links.forEach((link) => {
      byId.set(link.getAttribute("href").slice(1), link);
    });

    function setActive(id) {
      links.forEach((link) => link.classList.remove("active"));
      const target = byId.get(id);
      if (target) target.classList.add("active");
    }

    setActive(sections[0].id);

    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible.length) {
          setActive(visible[0].target.id);
        }
      },
      { rootMargin: "-15% 0px -70% 0px", threshold: [0, 0.1] }
    );

    sections.forEach((section) => observer.observe(section));
  }

  /* -------------------- Copy Buttons -------------------- */
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    return new Promise((resolve, reject) => {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.style.position = "fixed";
      ta.style.left = "-9999px";
      document.body.appendChild(ta);
      ta.select();
      try {
        const ok = document.execCommand("copy");
        document.body.removeChild(ta);
        if (ok) resolve();
        else reject(new Error("Copy failed"));
      } catch (err) {
        document.body.removeChild(ta);
        reject(err);
      }
    });
  }

  function initCopyButtons() {
    document.querySelectorAll(".code-block").forEach((block) => {
      const btn = block.querySelector(".copy-btn");
      const code = block.querySelector("pre code");
      if (!btn || !code) return;

      btn.addEventListener("click", () => {
        copyText(code.textContent)
          .then(() => {
            btn.textContent = "Copied";
            btn.classList.add("copied");
            window.setTimeout(() => {
              btn.textContent = "Copy";
              btn.classList.remove("copied");
            }, 1500);
          })
          .catch(() => {
            btn.textContent = "Failed";
            window.setTimeout(() => {
              btn.textContent = "Copy";
            }, 1500);
          });
      });
    });
  }

  /* -------------------- Distribution Package Tabs -------------------- */
  function detectDistroFromStrings(ua, platform) {
    const u = (ua || "").toLowerCase();
    const p = (platform || "").toLowerCase();

    if (u.includes("android") || p === "android") return "termux";
    if (u.includes("freebsd") || p.includes("freebsd")) return "freebsd";

    if (/\b(ubuntu|debian|kali|raspbian|devuan|linux\s*mint|pop!_os|elementary)\b/.test(u)) return "debian";
    if (/\b(arch|manjaro|endeavouros|garuda|cachyos|steamos)\b/.test(u)) return "arch";
    if (/\b(fedora|nobara|bazzite)\b/.test(u)) return "fedora";
    if (/\balpine\b/.test(u)) return "alpine";
    if (/\bnixos\b/.test(u)) return "nixos";
    if (/\bvoid\b/.test(u)) return "void";
    if (/\bgentoo\b/.test(u)) return "gentoo";
    if (/\bguix\b/.test(u)) return "guix";
    if (/\bslackware\b/.test(u)) return "slackware";

    const isIOS = /iphone|ipad|ipod/.test(u);
    if (!isIOS && (p === "macos" || p.includes("mac") || u.includes("macintosh") || u.includes("mac os x"))) {
      return "homebrew";
    }

    return null;
  }

  function detectDistroSync() {
    const ua = navigator.userAgent || "";
    const uaDataPlatform = navigator.userAgentData && navigator.userAgentData.platform;
    const platform = uaDataPlatform || navigator.platform || "";
    return detectDistroFromStrings(ua, platform);
  }

  function initDistroTabs() {
    const container = document.getElementById("distro-tabs");
    if (!container) return;

    const tabs = Array.from(container.querySelectorAll("[role='tab'][data-distro]"));
    const panels = Array.from(container.querySelectorAll("[role='tabpanel'][data-distro]"));
    if (!tabs.length || !panels.length) return;

    const validDistros = new Set(tabs.map((tab) => tab.getAttribute("data-distro")));
    let userSelected = false;

    function selectDistro(id, { focus = false, detected = false } = {}) {
      const target = validDistros.has(id) ? id : tabs[0].getAttribute("data-distro");
      tabs.forEach((tab) => {
        const active = tab.getAttribute("data-distro") === target;
        tab.classList.toggle("active", active);
        tab.setAttribute("aria-selected", active ? "true" : "false");
        tab.setAttribute("tabindex", active ? "0" : "-1");
        if (active && focus) tab.focus();
      });

      panels.forEach((panel) => {
        const active = panel.getAttribute("data-distro") === target;
        panel.hidden = !active;
        const badge = panel.querySelector(".distro-detected-badge");
        if (badge && detected) {
          badge.hidden = !active;
        }
      });
    }

    tabs.forEach((tab, idx) => {
      tab.addEventListener("click", () => {
        userSelected = true;
        selectDistro(tab.getAttribute("data-distro"));
      });

      tab.addEventListener("keydown", (event) => {
        let nextIdx = null;
        if (event.key === "ArrowRight") nextIdx = (idx + 1) % tabs.length;
        else if (event.key === "ArrowLeft") nextIdx = (idx - 1 + tabs.length) % tabs.length;
        else if (event.key === "Home") nextIdx = 0;
        else if (event.key === "End") nextIdx = tabs.length - 1;

        if (nextIdx !== null) {
          event.preventDefault();
          userSelected = true;
          selectDistro(tabs[nextIdx].getAttribute("data-distro"), { focus: true });
        }
      });
    });

    const detected = detectDistroSync();
    if (detected && validDistros.has(detected)) {
      selectDistro(detected, { detected: true });
      return;
    }

    selectDistro(tabs[0].getAttribute("data-distro"));

    if (navigator.userAgentData && typeof navigator.userAgentData.getHighEntropyValues === "function") {
      navigator.userAgentData
        .getHighEntropyValues(["platform"])
        .then((values) => {
          if (userSelected) return;
          const asyncDetected = detectDistroFromStrings(navigator.userAgent || "", values && values.platform);
          if (asyncDetected && validDistros.has(asyncDetected)) {
            selectDistro(asyncDetected, { detected: true });
          }
        })
        .catch(() => {
          // Ignore Client Hints permission/rejection errors.
        });
    }
  }

  /* -------------------- Backend Filters -------------------- */
  function initBackendFilters() {
    const pills = Array.from(document.querySelectorAll("[data-backend-filter]"));
    const cards = Array.from(document.querySelectorAll(".backend-card[data-category]"));
    const countEl = document.getElementById("backend-filter-count");
    if (!pills.length || !cards.length) return;

    function applyFilter(filter) {
      let shown = 0;
      cards.forEach((card) => {
        const cat = card.getAttribute("data-category");
        const match = filter === "all" || cat === filter;
        card.hidden = !match;
        if (match) shown += 1;
      });
      pills.forEach((pill) => {
        const active = pill.getAttribute("data-backend-filter") === filter;
        pill.classList.toggle("active", active);
        pill.setAttribute("aria-pressed", active ? "true" : "false");
      });
      if (countEl) {
        countEl.textContent = `Showing ${shown} of ${cards.length} backends`;
      }
    }

    pills.forEach((pill) => {
      pill.addEventListener("click", () => {
        applyFilter(pill.getAttribute("data-backend-filter"));
      });
    });

    applyFilter("all");
  }

  /* -------------------- Interactive wegorc Builder -------------------- */
  function quoteShell(value) {
    if (/^[A-Za-z0-9_./:@,=-]+$/.test(value)) return value;
    return `'${value.replace(/'/g, "'\\''")}'`;
  }

  function initConfigBuilder() {
    const form = document.getElementById("wegorc-builder");
    if (!form) return;

    const backendEl = document.getElementById("cfg-backend");
    const locationEl = document.getElementById("cfg-location");
    const locationHintEl = document.getElementById("cfg-location-hint");
    const frontendEl = document.getElementById("cfg-frontend");
    const unitsEl = document.getElementById("cfg-units");
    const daysEl = document.getElementById("cfg-days");
    const cacheEl = document.getElementById("cfg-cache");
    const monochromeEl = document.getElementById("cfg-monochrome");

    const authModeWrap = document.getElementById("cfg-auth-mode-wrap");
    const authValueWrap = document.getElementById("cfg-auth-value-wrap");
    const authValueLabel = document.getElementById("cfg-auth-value-label");
    const authValueEl = document.getElementById("cfg-auth-value");
    const authHintEl = document.getElementById("cfg-auth-hint");
    const userAgentWrap = document.getElementById("cfg-ua-wrap");
    const userAgentEl = document.getElementById("cfg-ua");
    const langWrap = document.getElementById("cfg-lang-wrap");
    const langEl = document.getElementById("cfg-lang");

    const wegorcOut = document.getElementById("cfg-wegorc-output");
    const cliOut = document.getElementById("cfg-cli-output");
    const noteEl = document.getElementById("cfg-backend-note");

    let lastLocationType = BACKENDS[backendEl.value].locationType;
    let locationEditedByUser = false;

    locationEl.addEventListener("input", () => {
      locationEditedByUser = true;
    });

    function getAuthMode() {
      const checked = form.querySelector("input[name='cfg-auth-mode']:checked");
      return checked ? checked.value : "file";
    }

    function syncBackendFields() {
      const meta = BACKENDS[backendEl.value];
      if (!meta) return;

      locationEl.placeholder = meta.placeholder;
      if (!locationEditedByUser || lastLocationType !== meta.locationType || !locationEl.value.trim()) {
        locationEl.value = meta.defaultLocation;
        locationEditedByUser = false;
      }
      lastLocationType = meta.locationType;

      if (meta.locationType === "coords") {
        locationHintEl.textContent = "Requires latitude,longitude format.";
      } else if (meta.locationType === "file") {
        locationHintEl.textContent = "Path to a local iface.Data JSON file.";
      } else {
        locationHintEl.textContent = "Accepts city name or latitude,longitude.";
      }

      const showKeyFields = meta.authType === "key" || meta.authType === "optional-key";
      authModeWrap.hidden = !showKeyFields;
      authValueWrap.hidden = !showKeyFields;
      if (showKeyFields) {
        const mode = getAuthMode();
        const isOptional = meta.authType === "optional-key";
        if (mode === "file") {
          authValueLabel.textContent = isOptional
            ? `API key file (optional commercial — ${meta.keyFileFlag})`
            : `API key file (${meta.keyFileFlag})`;
          authValueEl.placeholder = meta.keyFilePlaceholder;
          authHintEl.textContent = "Recommended: keeps secrets out of wegorc. Whitespace is trimmed automatically.";
        } else {
          authValueLabel.textContent = isOptional
            ? `API key (optional commercial — ${meta.keyFlag})`
            : `API key (${meta.keyFlag})`;
          authValueEl.placeholder = meta.keyPlaceholder;
          authHintEl.textContent = "Inline keys take precedence if both *-api-key and *-api-key-file are set.";
        }
      }

      userAgentWrap.hidden = meta.authType !== "user-agent";
      if (meta.authType === "user-agent" && !userAgentEl.value.trim()) {
        userAgentEl.value = meta.userAgentDefault;
      }

      langWrap.hidden = false;
      render();
    }

    function render() {
      const meta = BACKENDS[backendEl.value];
      if (!meta) return;

      const loc = locationEl.value.trim() || meta.defaultLocation;
      const frontend = frontendEl.value;
      const units = unitsEl.value;
      let days = parseInt(daysEl.value, 10);
      if (Number.isNaN(days) || days < 1) days = 1;
      if (days > 7) days = 7;
      const cache = cacheEl.value;
      const monochrome = monochromeEl.checked;
      const lang = langEl.value.trim();
      const mode = getAuthMode();
      const authVal = authValueEl.value.trim();
      const ua = userAgentEl.value.trim() || meta.userAgentDefault || "";

      const lines = [
        `backend=${meta.name}`,
        `location=${loc}`,
        `days=${days}`,
        `units=${units}`,
        `frontend=${frontend}`
      ];

      if (cache !== "1h") {
        lines.push(`cache-ttl=${cache}`);
      }
      if (monochrome) {
        lines.push("monochrome=true");
      }

      const cli = ["wego", "-b", meta.name, "-l", quoteShell(loc)];

      if (meta.authType === "key" || meta.authType === "optional-key") {
        const keyFlag = mode === "file" ? meta.keyFileFlag : meta.keyFlag;
        const placeholder = mode === "file" ? meta.keyFilePlaceholder : meta.keyPlaceholder;
        if (meta.authType === "key" || authVal) {
          const val = authVal || placeholder;
          lines.push(`${keyFlag}=${val}`);
          cli.push(`-${keyFlag}`, quoteShell(val));
        }
      } else if (meta.authType === "user-agent") {
        lines.push(`${meta.userAgentFlag}=${ua}`);
        cli.push(`-${meta.userAgentFlag}`, quoteShell(ua));
      }

      if (lang && lang !== "en") {
        lines.push(`lang=${lang}`);
        cli.push("--lang", quoteShell(lang));
      }

      if (days !== 3) cli.push("-d", String(days));
      if (units !== "metric") cli.push("-u", units);
      if (frontend !== "aat") cli.push("-f", frontend);
      if (cache !== "1h") cli.push("--cache-ttl", cache);
      if (monochrome) cli.push("--monochrome");

      wegorcOut.textContent = lines.join("\n");
      cliOut.textContent = cli.join(" ");

      noteEl.innerHTML = "";
      const strong = document.createElement("strong");
      strong.textContent = `${meta.name}: `;
      noteEl.appendChild(strong);
      noteEl.appendChild(document.createTextNode(meta.note));
      if (meta.link && meta.linkLabel) {
        noteEl.appendChild(document.createTextNode(" "));
        const link = document.createElement("a");
        link.href = meta.link;
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        link.textContent = `${meta.linkLabel} ↗`;
        noteEl.appendChild(link);
      }
    }

    backendEl.addEventListener("change", syncBackendFields);
    form.querySelectorAll("input, select").forEach((el) => {
      if (el === backendEl) return;
      el.addEventListener("input", () => {
        if (el.name === "cfg-auth-mode") syncBackendFields();
        else render();
      });
      el.addEventListener("change", () => {
        if (el.name === "cfg-auth-mode") syncBackendFields();
        else render();
      });
    });

    syncBackendFields();
  }

  /* -------------------- Init -------------------- */
  root.classList.add("js");
  initTheme();
  initDrawer();
  initScrollSpy();
  initCopyButtons();
  initDistroTabs();
  initBackendFilters();
  initConfigBuilder();
})();
