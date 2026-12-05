(() => {
  const state = {
    unit: "C",
    activeTab: "forecast",
    report: null,
    searchTimer: null,
  };

  const els = {
    themeMeta: document.getElementById("theme-color-meta"),
    searchInput: document.getElementById("city-search"),
    searchResults: document.getElementById("city-results"),
    locateBtn: document.getElementById("locate-btn"),
    unitC: document.getElementById("unit-c"),
    unitF: document.getElementById("unit-f"),
    cityHeading: document.getElementById("city-heading"),
    cityMeta: document.getElementById("city-meta"),
    currentTemp: document.getElementById("current-temp"),
    currentIcon: document.getElementById("current-icon"),
    currentCondition: document.getElementById("current-condition"),
    currentFeels: document.getElementById("current-feels"),
    currentHiLo: document.getElementById("current-hi-lo"),
    thermalLabel: document.getElementById("thermal-label"),
    thermalMarker: document.getElementById("thermal-marker"),
    historyDeltaInline: document.getElementById("history-delta-inline"),
    hourlyRange: document.getElementById("hourly-range"),
    updatedAt: document.getElementById("updated-at"),
    hourlyChart: document.getElementById("hourly-chart"),
    hourlyTicks: document.getElementById("hourly-ticks"),
    daylightSummary: document.getElementById("daylight-summary"),
    metricWind: document.getElementById("metric-wind"),
    metricWindDir: document.getElementById("metric-wind-dir"),
    metricHumidity: document.getElementById("metric-humidity"),
    metricCloud: document.getElementById("metric-cloud"),
    metricPressure: document.getElementById("metric-pressure"),
    metricUv: document.getElementById("metric-uv"),
    metricPrecip: document.getElementById("metric-precip"),
    outlookSubtitle: document.getElementById("outlook-subtitle"),
    tabForecast: document.getElementById("tab-forecast"),
    tabHistory: document.getElementById("tab-history"),
    panelForecast: document.getElementById("panel-forecast"),
    panelHistory: document.getElementById("panel-history"),
    dailyList: document.getElementById("daily-list"),
    histAvgHigh: document.getElementById("hist-avg-high"),
    histAvgLow: document.getElementById("hist-avg-low"),
    histDelta: document.getElementById("hist-delta"),
    histDeltaDesc: document.getElementById("hist-delta-desc"),
    historyList: document.getElementById("history-list"),
    statusBanner: document.getElementById("status-banner"),
    presets: Array.from(document.querySelectorAll(".preset-pill")),
  };

  function toUnit(celsius) {
    return state.unit === "F" ? (celsius * 9) / 5 + 32 : celsius;
  }

  function formatTemp(celsius) {
    return `${Math.round(toUnit(celsius))}°${state.unit}`;
  }

  function formatTempNum(celsius) {
    return `${Math.round(toUnit(celsius))}°`;
  }

  function formatDelta(deltaC) {
    const val = state.unit === "F" ? (deltaC * 9) / 5 : deltaC;
    const sign = val > 0 ? "+" : "";
    return `${sign}${val.toFixed(1)}°${state.unit}`;
  }

  function compassDirection(deg) {
    const dirs = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"];
    return dirs[Math.round(deg / 45) % 8];
  }

  function formatHour(iso) {
    if (!iso || iso.length < 16) return "--:--";
    if (iso.endsWith("Z")) {
      const dt = new Date(iso);
      if (!Number.isNaN(dt.getTime())) {
        return dt.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
      }
    }
    return iso.slice(11, 16);
  }

  function formatDayName(dateStr, index, isHistory = false) {
    if (!isHistory && index === 0) return "Today";
    if (isHistory && index === 0) return "Yesterday";
    const dt = new Date(`${dateStr}T12:00:00`);
    return dt.toLocaleDateString("en-US", { weekday: "short", month: "short", day: "numeric" });
  }

  function weatherSvg(icon) {
    const stroke = 'fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"';
    switch (icon) {
      case "clear-day":
        return `<svg viewBox="0 0 24 24" ${stroke}><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M4.93 19.07l1.41-1.41m11.32-11.32 1.41-1.41"/></svg>`;
      case "clear-night":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5Z"/></svg>`;
      case "partly-cloudy-day":
      case "partly-cloudy-night":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M12 4v2m6.36.64-1.41 1.41M20 12h-2M6.34 7.05 4.93 5.64"/><path d="M8.5 19h8a4 4 0 0 0 .5-7.97A5.5 5.5 0 0 0 6.3 12.2 3.5 3.5 0 0 0 8.5 19Z"/></svg>`;
      case "rain":
      case "drizzle":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M6.5 15h11a4 4 0 0 0 .4-7.98A5.5 5.5 0 0 0 7.2 8.2 3.5 3.5 0 0 0 6.5 15Z"/><path d="M8 18v2m4-2v3m4-3v2"/></svg>`;
      case "snow":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M6.5 15h11a4 4 0 0 0 .4-7.98A5.5 5.5 0 0 0 7.2 8.2 3.5 3.5 0 0 0 6.5 15Z"/><path d="M8 19h.01M12 20h.01M16 19h.01"/></svg>`;
      case "storm":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M6.5 14h11a4 4 0 0 0 .4-7.98A5.5 5.5 0 0 0 7.2 7.2 3.5 3.5 0 0 0 6.5 14Z"/><path d="m13 14-3 5h4l-2 4"/></svg>`;
      case "fog":
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M4 10h16M3 14h18M6 18h12"/></svg>`;
      default:
        return `<svg viewBox="0 0 24 24" ${stroke}><path d="M6.5 18h11a4 4 0 0 0 .4-7.98A5.5 5.5 0 0 0 7.2 11.2 3.5 3.5 0 0 0 6.5 18Z"/></svg>`;
    }
  }

  function resolveMood(current) {
    switch (current.icon) {
      case "clear-day":
        return { key: "clear-day", phrase: "Clear daylight sky", themeColor: "#1b140f" };
      case "clear-night":
        return { key: "clear-night", phrase: "Still night sky", themeColor: "#0e121f" };
      case "partly-cloudy-day":
      case "partly-cloudy-night":
        return {
          key: current.isDay ? "partly-cloudy" : "clear-night",
          phrase: current.isDay ? "Broken cloud cover" : "Quiet night clouds",
          themeColor: current.isDay ? "#14181e" : "#0e121f",
        };
      case "rain":
      case "drizzle":
        return { key: "rain", phrase: "Rain moving through", themeColor: "#101721" };
      case "snow":
        return { key: "snow", phrase: "Cold snowfall", themeColor: "#161c24" };
      case "storm":
        return { key: "storm", phrase: "Active storm front", themeColor: "#12101e" };
      case "fog":
        return { key: "fog", phrase: "Low mist and haze", themeColor: "#1c1c1a" };
      default:
        return { key: "cloudy", phrase: "Overcast ceiling", themeColor: "#14181e" };
    }
  }

  function resolveTemperatureBand(tempC) {
    // Map -10°C..42°C onto 4%..96% track position
    const pct = Math.min(96, Math.max(4, ((tempC + 10) / 52) * 100));
    if (tempC <= 0) return { key: "freezing", label: "Freezing conditions", pct };
    if (tempC <= 11) return { key: "cold", label: "Cold air", pct };
    if (tempC <= 21) return { key: "mild", label: "Mild and temperate", pct };
    if (tempC <= 30) return { key: "warm", label: "Warm conditions", pct };
    return { key: "hot", label: "Hot thermal load", pct };
  }

  function applyAtmosphere(current) {
    const mood = resolveMood(current);
    const tempBand = resolveTemperatureBand(current.temperatureC);
    document.documentElement.dataset.mood = mood.key;
    document.documentElement.dataset.temp = tempBand.key;
    if (els.themeMeta) {
      els.themeMeta.setAttribute("content", mood.themeColor);
    }
    els.thermalLabel.textContent = tempBand.label;
    els.thermalMarker.style.left = `${tempBand.pct.toFixed(1)}%`;
    return { mood, tempBand };
  }

  function showStatus(msg) {
    if (!msg) {
      els.statusBanner.hidden = true;
      els.statusBanner.textContent = "";
      return;
    }
    els.statusBanner.textContent = msg;
    els.statusBanner.hidden = false;
  }

  function renderChart(hourly) {
    if (!hourly || hourly.length === 0) return;

    const w = 600;
    const h = 210;
    const padX = 24;
    const padTop = 32;
    const padBottom = 32;

    const temps = hourly.map((p) => p.temperatureC);
    const minT = Math.min(...temps);
    const maxT = Math.max(...temps);
    const span = Math.max(maxT - minT, 1);

    els.hourlyRange.textContent = `Low ${formatTemp(minT)}, high ${formatTemp(maxT)} over 24 hours`;

    const coords = hourly.map((pt, i) => {
      const x = padX + (i / Math.max(hourly.length - 1, 1)) * (w - padX * 2);
      const y = h - padBottom - ((pt.temperatureC - minT) / span) * (h - padTop - padBottom);
      return { x, y, pt };
    });

    const linePath = coords
      .map((c, idx) => `${idx === 0 ? "M" : "L"} ${c.x.toFixed(1)} ${c.y.toFixed(1)}`)
      .join(" ");

    const peak = coords.reduce((best, cur) => (cur.pt.temperatureC > best.pt.temperatureC ? cur : best), coords[0]);
    const live = coords[0];

    els.hourlyChart.innerHTML = `
      <svg viewBox="0 0 ${w} ${h}" class="curve-svg" aria-hidden="true">
        <defs>
          <linearGradient id="thermal-curve-ramp" x1="0%" y1="100%" x2="0%" y2="0%">
            <stop offset="0%" stop-color="var(--temp-ramp-start)" />
            <stop offset="55%" stop-color="var(--temp-ramp-mid)" />
            <stop offset="100%" stop-color="var(--temp-ramp-end)" />
          </linearGradient>
        </defs>
        <line x1="${padX}" y1="${padTop}" x2="${w - padX}" y2="${padTop}" class="chart-grid-line" />
        <line x1="${padX}" y1="${(padTop + h - padBottom) / 2}" x2="${w - padX}" y2="${(padTop + h - padBottom) / 2}" class="chart-grid-line" />
        <line x1="${padX}" y1="${h - padBottom}" x2="${w - padX}" y2="${h - padBottom}" class="chart-axis" />
        <path d="${linePath}" fill="none" stroke="url(#thermal-curve-ramp)" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
        <circle cx="${live.x.toFixed(1)}" cy="${live.y.toFixed(1)}" r="6" fill="var(--color-accent)" />
        <text x="${Math.min(Math.max(peak.x, 42), w - 42).toFixed(1)}" y="${Math.max(peak.y - 12, 18).toFixed(1)}" text-anchor="middle" class="chart-temp-label">${formatTemp(peak.pt.temperatureC)}</text>
        <text x="${padX}" y="${h - 8}" class="chart-label">Now</text>
        <text x="${w / 2}" y="${h - 8}" text-anchor="middle" class="chart-label">+12 h</text>
        <text x="${w - padX}" y="${h - 8}" text-anchor="end" class="chart-label">+24 h</text>
      </svg>
    `;

    const sampleIndices = [0, 3, 6, 9, 12, 15, 18, 21].filter((idx) => idx < hourly.length);
    els.hourlyTicks.innerHTML = sampleIndices
      .map((idx) => {
        const pt = hourly[idx];
        return `
          <div class="hour-tick">
            <span class="hour-tick-time">${idx === 0 ? "Now" : formatHour(pt.time)}</span>
            <span class="hour-tick-temp">${formatTemp(pt.temperatureC)}</span>
            <span class="hour-tick-rain">${pt.precipProb}% rain</span>
          </div>
        `;
      })
      .join("");
  }

  function renderDailyRows(targetEl, days, isHistory = false) {
    if (!days || days.length === 0) {
      targetEl.innerHTML = `<p class="empty-history">Historical observations are temporarily unavailable for this station.</p>`;
      return;
    }

    const ordered = isHistory ? [...days].reverse() : days;
    const weekMin = Math.min(...ordered.map((d) => d.tempMinC));
    const weekMax = Math.max(...ordered.map((d) => d.tempMaxC));
    const span = Math.max(weekMax - weekMin, 1);

    targetEl.innerHTML = ordered
      .map((day, idx) => {
        const leftPct = ((day.tempMinC - weekMin) / span) * 100;
        const widthPct = Math.max(((day.tempMaxC - day.tempMinC) / span) * 100, 6);
        const precipLabel = isHistory
          ? `${Math.round(day.windSpeedMaxKmh)} km/h`
          : `${day.precipProbMax}% rain`;
        return `
          <div class="daily-row" role="listitem">
            <span class="daily-day">${formatDayName(day.date, idx, isHistory)}</span>
            <span class="daily-cond">
              <span class="weather-icon weather-icon--sm" aria-hidden="true">${weatherSvg(day.icon)}</span>
              <span>${day.condition}</span>
            </span>
            <span class="daily-precip">${precipLabel}</span>
            <span class="daily-temp daily-temp--min">${formatTempNum(day.tempMinC)}</span>
            <div class="range-rail" aria-hidden="true">
              <div class="range-fill" style="left:${leftPct.toFixed(1)}%;width:${widthPct.toFixed(1)}%"></div>
            </div>
            <span class="daily-temp">${formatTempNum(day.tempMaxC)}</span>
          </div>
        `;
      })
      .join("");
  }

  function renderHistorySummary(history, currentTempC, today) {
    if (!history || history.length === 0) {
      els.histAvgHigh.textContent = "0°";
      els.histAvgLow.textContent = "0°";
      els.histDelta.textContent = "0°";
      els.histDeltaDesc.textContent = "Archive unavailable";
      els.historyDeltaInline.textContent = "Past 7-day archive unavailable";
      return;
    }

    const avgHigh = history.reduce((sum, d) => sum + d.tempMaxC, 0) / history.length;
    const avgLow = history.reduce((sum, d) => sum + d.tempMinC, 0) / history.length;
    const histMean = (avgHigh + avgLow) / 2;
    const todayMean = today ? (today.tempMaxC + today.tempMinC) / 2 : currentTempC;
    const deltaC = todayMean - histMean;

    els.histAvgHigh.textContent = formatTemp(avgHigh);
    els.histAvgLow.textContent = formatTemp(avgLow);
    els.histDelta.textContent = formatDelta(deltaC);

    const direction = Math.abs(deltaC) < 0.4
      ? "In line with past 7-day average"
      : deltaC > 0
        ? "Warmer than past 7-day average"
        : "Cooler than past 7-day average";

    els.histDeltaDesc.textContent = direction;
    els.historyDeltaInline.textContent = `${formatDelta(deltaC)} vs 7-day avg`;
  }

  function renderReport(report) {
    state.report = report;
    const { location, current, hourly, daily, history } = report;
    const { mood } = applyAtmosphere(current);

    els.cityHeading.textContent = location.name;
    const placeParts = [location.region, location.country].filter(Boolean);
    els.cityMeta.textContent = placeParts.length > 0
      ? `${placeParts.join(", ")}. ${mood.phrase}.`
      : `${mood.phrase}.`;

    const today = daily && daily[0];
    els.currentTemp.textContent = formatTemp(current.temperatureC);
    els.currentIcon.innerHTML = weatherSvg(current.icon);
    els.currentCondition.textContent = current.condition;
    els.currentFeels.textContent = `Feels like ${formatTemp(current.apparentTempC)}`;
    els.currentHiLo.textContent = today
      ? `High ${formatTemp(today.tempMaxC)}, low ${formatTemp(today.tempMinC)}`
      : "Live observation";
    els.updatedAt.textContent = report.cached ? "Cached reading" : "Live reading";

    els.metricWind.textContent = `${Math.round(current.windSpeedKmh)} km/h`;
    els.metricWindDir.textContent = `From ${compassDirection(current.windDirection)} (${current.windDirection}°)`;
    els.metricHumidity.textContent = `${current.humidity}%`;
    els.metricCloud.textContent = `Cloud cover ${current.cloudCover}%`;
    els.metricPressure.textContent = `${Math.round(current.pressureHpa)} hPa`;

    els.metricUv.textContent = today ? today.uvIndexMax.toFixed(1) : "0.0";
    els.metricPrecip.textContent = `Precipitation ${current.precipitationMm.toFixed(1)} mm`;
    if (today) {
      els.daylightSummary.textContent = `Sunrise ${formatHour(today.sunrise)}, sunset ${formatHour(today.sunset)}`;
    }

    els.presets.forEach((btn) => {
      const match = btn.dataset.city.toLowerCase() === location.name.toLowerCase();
      btn.classList.toggle("is-active", match);
    });

    renderChart(hourly);
    renderDailyRows(els.dailyList, daily, false);
    renderHistorySummary(history, current.temperatureC, today);
    renderDailyRows(els.historyList, history, true);
    showStatus("");
  }

  function setTab(tab) {
    state.activeTab = tab;
    const isForecast = tab === "forecast";
    els.tabForecast.classList.toggle("is-active", isForecast);
    els.tabHistory.classList.toggle("is-active", !isForecast);
    els.tabForecast.setAttribute("aria-selected", String(isForecast));
    els.tabHistory.setAttribute("aria-selected", String(!isForecast));
    els.panelForecast.hidden = !isForecast;
    els.panelHistory.hidden = isForecast;
    els.outlookSubtitle.textContent = isForecast
      ? "Seven-day outlook scaled across the week"
      : "Recorded temperatures from the past seven days";
  }

  els.tabForecast.addEventListener("click", () => setTab("forecast"));
  els.tabHistory.addEventListener("click", () => setTab("history"));

  async function loadWeather(params) {
    try {
      const qs = new URLSearchParams(params);
      const res = await fetch(`/api/v1/weather?${qs.toString()}`);
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.error || "Unable to load weather");
      }
      const data = await res.json();
      renderReport(data);
    } catch (err) {
      showStatus(err.message || "Unable to load weather right now.");
    }
  }

  function closeResults() {
    els.searchResults.hidden = true;
    els.searchResults.innerHTML = "";
    els.searchInput.setAttribute("aria-expanded", "false");
  }

  async function searchCities(query) {
    if (query.trim().length < 2) {
      closeResults();
      return;
    }
    try {
      const res = await fetch(`/api/v1/cities?q=${encodeURIComponent(query.trim())}`);
      if (!res.ok) return;
      const data = await res.json();
      const cities = data.cities || [];
      if (cities.length === 0) {
        closeResults();
        return;
      }
      els.searchResults.innerHTML = cities
        .map(
          (c, i) => `
          <li role="option">
            <button class="search-result-btn" type="button" data-idx="${i}">
              <span>${c.name}</span>
              <span class="search-result-sub">${[c.region, c.country].filter(Boolean).join(", ")}</span>
            </button>
          </li>`
        )
        .join("");

      els.searchResults.querySelectorAll(".search-result-btn").forEach((btn) => {
        btn.addEventListener("click", () => {
          const city = cities[Number(btn.dataset.idx)];
          els.searchInput.value = city.name;
          closeResults();
          loadWeather({
            lat: city.lat,
            lon: city.lon,
            name: city.name,
            region: city.region || "",
            country: city.country || "",
          });
        });
      });

      els.searchResults.hidden = false;
      els.searchInput.setAttribute("aria-expanded", "true");
    } catch {
      closeResults();
    }
  }

  els.searchInput.addEventListener("input", (e) => {
    clearTimeout(state.searchTimer);
    const val = e.target.value;
    state.searchTimer = setTimeout(() => searchCities(val), 220);
  });

  els.searchInput.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      closeResults();
    } else if (e.key === "Enter" && els.searchInput.value.trim().length >= 2) {
      e.preventDefault();
      const q = els.searchInput.value.trim();
      closeResults();
      loadWeather({ city: q });
    }
  });

  document.addEventListener("click", (e) => {
    if (!els.searchInput.contains(e.target) && !els.searchResults.contains(e.target)) {
      closeResults();
    }
  });

  els.presets.forEach((btn) => {
    btn.addEventListener("click", () => {
      loadWeather({ city: btn.dataset.city });
    });
  });

  els.locateBtn.addEventListener("click", () => {
    detectCurrentLocation(true);
  });

  async function fallbackToIPLocation() {
    try {
      const res = await fetch("/api/v1/locate");
      if (!res.ok) throw new Error("ip lookup unavailable");
      const city = await res.json();
      if (city && typeof city.lat === "number" && typeof city.lon === "number") {
        await loadWeather({
          lat: city.lat.toFixed(4),
          lon: city.lon.toFixed(4),
          name: city.name || "",
          region: city.region || "",
          country: city.country || "",
        });
        return;
      }
    } catch {
      // Fall through to default station
    }
    await loadWeather({ city: "Reykjavik" });
  }

  function detectCurrentLocation(userTriggered = false) {
    if (!navigator.geolocation) {
      if (userTriggered) {
        showStatus("Browser geolocation is unavailable; detecting approximate location...");
      }
      fallbackToIPLocation();
      return;
    }
    if (userTriggered) {
      showStatus("Requesting your coordinates...");
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        loadWeather({
          lat: pos.coords.latitude.toFixed(4),
          lon: pos.coords.longitude.toFixed(4),
        });
      },
      () => {
        if (userTriggered) {
          showStatus("Location access declined; using approximate network location.");
        }
        fallbackToIPLocation();
      },
      { timeout: 5000, maximumAge: 300000 }
    );
  }

  function setUnit(unit) {
    if (state.unit === unit) return;
    state.unit = unit;
    els.unitC.classList.toggle("is-active", unit === "C");
    els.unitF.classList.toggle("is-active", unit === "F");
    els.unitC.setAttribute("aria-pressed", String(unit === "C"));
    els.unitF.setAttribute("aria-pressed", String(unit === "F"));
    if (state.report) renderReport(state.report);
  }

  els.unitC.addEventListener("click", () => setUnit("C"));
  els.unitF.addEventListener("click", () => setUnit("F"));

  detectCurrentLocation(false);
})();
