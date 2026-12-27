/* 구형 사파리에서 바로 실행되도록 ES5 문법만 쓴다. 빌드 과정이 없다. */
(function () {
  'use strict';

  var DOW = ['일', '월', '화', '수', '목', '금', '토'];
  var Data = window.Data;
  var config = { clock24h: false, extraHolidays: [] };
  var place = null;       // 표시하는 지역. 지도에서 고른 값은 이 기기에만 저장된다
  var calendar = { holidays: {}, lunar: [] };
  var weather = null;
  var view = null;        // 달력에서 보고 있는 달의 1일
  var lastMinute = '';
  var lastTouch = 0, lastTry = 0, version = '';

  function $(id) { return document.getElementById(id); }
  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function iso(d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); }
  function parseDay(s) { return new Date(+s.slice(0, 4), +s.slice(5, 7) - 1, +s.slice(8, 10)); }
  function addDays(d, n) { return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n); }
  function daysBetween(a, b) {
    return Math.round((Date.UTC(b.getFullYear(), b.getMonth(), b.getDate()) - Date.UTC(a.getFullYear(), a.getMonth(), a.getDate())) / 864e5);
  }
  // 선택한 지역의 현지 시각. 이 Date의 getHours() 등은 기기 시간대와 상관없이 현지 값을 준다.
  function localTime(offset) {
    var d = new Date();
    return has(offset) ? new Date(d.getTime() + (offset + d.getTimezoneOffset() * 60) * 1000) : d;
  }
  function placeNow() { return localTime(place && place.utcOffset); }
  function has(v) { return v !== null && v !== undefined; }
  function round(v) { return has(v) ? String(Math.round(v) + 0) : '-'; }
  function deg(v) { return has(v) ? round(v) + '°' : '-'; }
  function esc(s) {
    return String(s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; });
  }

  /* ---------- 통신과 저장 ---------- */
  function getJSON(url, ok, fail) {
    var x = new XMLHttpRequest();
    x.open('GET', url);
    x.timeout = 30000;
    x.onload = function () {
      var data = null;
      if (x.status === 200) { try { data = JSON.parse(x.responseText); } catch (e) { data = null; } }
      if (data) { ok(data); } else if (fail) { fail(); }
    };
    x.onerror = x.ontimeout = function () { if (fail) { fail(); } };
    x.send();
  }
  function remember(key, v) { try { localStorage.setItem('homepad.' + key, JSON.stringify(v)); } catch (e) { /* 저장 공간 없음 */ } }
  function recall(key) { try { return JSON.parse(localStorage.getItem('homepad.' + key)); } catch (e) { return null; } }

  /* ---------- 날씨 표현 ---------- */
  function describe(code, isDay) { // WMO 날씨 코드 → [설명, 아이콘]
    if (!has(code)) { return ['날씨 정보 없음', '']; }
    if (code === 0) { return ['맑음', isDay ? 'sun' : 'moon']; }
    if (code === 1) { return ['대체로 맑음', isDay ? 'sun' : 'moon']; }
    if (code === 2) { return ['구름 조금', isDay ? 'part' : 'partn']; }
    if (code === 3) { return ['흐림', 'cloud']; }
    if (code === 45 || code === 48) { return ['안개', 'fog']; }
    if (code <= 55) { return ['이슬비', 'rain']; }
    if (code === 56 || code === 57 || code === 66 || code === 67) { return ['어는 비', 'sleet']; }
    if (code <= 65) { return [code === 65 ? '강한 비' : '비', 'rain']; }
    if (code <= 77) { return [code === 75 ? '많은 눈' : '눈', 'snow']; }
    if (code <= 82) { return ['소나기', 'rain']; }
    if (code <= 86) { return ['소낙눈', 'snow']; }
    return ['뇌우', 'storm'];
  }

  var CLOUD = '<path d="M14 36a8 8 0 0 1 .6-16 11.500 11.500 0 0 1 21.800 1.800A7.200 7.200 0 0 1 36 36z" fill="FILL"/>';
  var SUN = '<g fill="none" stroke="var(--hot)" stroke-width="3" stroke-linecap="round"><path d="M24 4v5M24 39v5M4 24h5M39 24h5M9.900 9.900l3.500 3.500M34.600 34.600l3.500 3.500M9.900 38.100l3.500-3.500M34.600 13.400l3.500-3.500"/></g><circle cx="24" cy="24" r="9" fill="var(--hot)"/>';
  var MOON = '<path d="M33 29.500A14 14 0 0 1 19.500 10 15 15 0 1 0 38 28.500a14 14 0 0 1-5 1z" fill="var(--hot)"/>';
  function cloud(fill) { return CLOUD.replace('FILL', fill || 'var(--soft)'); }
  function drops(d, color) { return '<path d="' + d + '" stroke="' + (color || 'var(--rain)') + '" stroke-width="3" stroke-linecap="round" fill="none"/>'; }
  function up(s) { return '<g transform="translate(0 -7)">' + s + '</g>'; }
  function small(s) { return '<g transform="translate(19 0) scale(.6)">' + s + '</g>'; }
  var ICONS = {
    sun: SUN, moon: MOON,
    part: small(SUN) + '<g transform="translate(-3 5)">' + cloud() + '</g>',
    partn: small(MOON) + '<g transform="translate(-3 5)">' + cloud() + '</g>',
    cloud: cloud(),
    fog: up(cloud()) + drops('M10 36h28M15 42h18', 'var(--soft)'),
    rain: up(cloud()) + drops('M17 35l-2.500 7M25 35l-2.500 7M33 35l-2.500 7'),
    snow: up(cloud()) + drops('M15 36v.01M24 36v.01M33 36v.01M19.500 42v.01M28.500 42v.01').replace('stroke-width="3"', 'stroke-width="4.500"'),
    sleet: up(cloud()) + drops('M17 35l-2.500 7M33 35l-2.500 7M24 38v.01'),
    storm: up(cloud()) + drops('M26 32l-5 6h6l-4 6', 'var(--hot)')
  };
  function icon(name, attrs) { return name ? '<svg class="i" viewBox="0 0 48 48" ' + (attrs || '') + '>' + ICONS[name] + '</svg>' : ''; }

  // 환경부 미세먼지 등급 기준(㎍/㎥)
  function dust(v, limits) {
    if (!has(v)) { return ['-', false]; }
    v = Math.round(v);
    var i = v <= limits[0] ? 0 : v <= limits[1] ? 1 : v <= limits[2] ? 2 : 3;
    return [['좋음', '보통', '나쁨', '매우 나쁨'][i] + ' ' + v, i >= 2];
  }

  function clockText(h, m) {
    if (config.clock24h) { return ['', pad(h) + ':' + pad(m)]; }
    return [h < 12 ? '오전' : '오후', (h % 12 || 12) + ':' + pad(m)];
  }
  function hourLabel(h) {
    if (!config.clock24h && h % 12 === 0) { return h ? '정오' : '자정'; }
    return config.clock24h ? h + '시' : (h < 12 ? '오전 ' : '오후 ') + (h % 12) + '시';
  }

  /* ---------- 달력 계산 ---------- */
  function lunarOf(d) {
    var s = iso(d), l = calendar.lunar;
    for (var i = l.length - 1; i >= 0; i--) {
      if (l[i][0] <= s) {
        var n = daysBetween(parseDay(l[i][0]), d) + 1;
        return n > 30 ? null : { month: l[i][1], leap: l[i][2], day: n };
      }
    }
    return null;
  }
  // 다음 휴일들. 이어지는 날은 하나의 연휴로 묶는다.
  function upcoming(from, count) {
    var groups = [], last = null;
    Object.keys(calendar.holidays).sort().forEach(function (k) {
      if (k <= from) { return; }
      var d = parseDay(k);
      if (last && daysBetween(last.end, d) === 1) { last.end = d; last.names = last.names.concat(calendar.holidays[k]); }
      else { last = { start: d, end: d, names: calendar.holidays[k].slice() }; groups.push(last); }
    });
    return groups.slice(0, count).map(function (g) {
      var name = g.names.join(', ');
      if (g.end > g.start) {
        var seen = {};
        name = g.names.map(function (n) { return n.replace(/ (연휴|대체공휴일)$/, ''); })
          .filter(function (n) { var first = !seen[n]; seen[n] = true; return first; }).join(', ') + ' 연휴';
      }
      return { name: name, start: g.start, end: g.end };
    });
  }
  function dayLabel(d) { return (d.getMonth() + 1) + '월 ' + d.getDate() + '일 ' + DOW[d.getDay()]; }

  /* ---------- 그리기 ---------- */
  function clockHTML(d) {
    var t = clockText(d.getHours(), d.getMinutes());
    return (t[0] ? '<span class="ampm">' + t[0] + '</span>' : '') + t[1];
  }
  function drawClock(now) {
    var t = clockText(now.getHours(), now.getMinutes());
    $('ampm').textContent = t[0];
    $('ampm').hidden = !t[0];
    $('time').textContent = t[1];
    $('side-time').innerHTML = clockHTML(now);
  }

  function drawDate(now) {
    var md = (now.getMonth() + 1) + '월 ' + now.getDate() + '일 ' + DOW[now.getDay()] + '요일';
    var l = lunarOf(now), today = calendar.holidays[iso(now)], next = upcoming(iso(now), 4);
    var sub = [];
    if (l) { sub.push('음력 ' + (l.leap ? '윤' : '') + l.month + '월 ' + l.day + '일'); }
    if (today) { sub.push(today.join(', ')); }
    else if (next.length) { sub.push(next[0].name + '까지 ' + daysBetween(now, next[0].start) + '일'); }
    $('date').textContent = md;
    $('date-sub').textContent = sub.join(' · ');
    $('side-date').textContent = md;
    $('upcoming').innerHTML = next.map(function (h) {
      var when = h.end > h.start ? dayLabel(h.start) + ' ~ ' + dayLabel(h.end) : dayLabel(h.start) + '요일';
      return '<li><div>' + esc(h.name) + '<small>' + when + '</small></div><span>D-' + daysBetween(now, h.start) + '</span></li>';
    }).join('');
  }

  function drawCalendar(now) {
    var first = view || new Date(now.getFullYear(), now.getMonth(), 1);
    var y = first.getFullYear(), m = first.getMonth(), today = iso(now);
    var weeks = Math.ceil((first.getDay() + new Date(y, m + 1, 0).getDate()) / 7);
    var start = addDays(first, -first.getDay()), html = '';
    for (var w = 0; w < weeks; w++) {
      html += '<div class="week">';
      for (var i = 0; i < 7; i++) {
        var d = addDays(start, w * 7 + i), key = iso(d), names = calendar.holidays[key], l = lunarOf(d);
        var showLunar = l && (l.day === 1 || l.day === 15 || i === 0);
        html += '<div class="cell' + (d.getMonth() !== m ? ' out' : '') + (key === today ? ' today' : '') + '">' +
          '<b class="' + (names || i === 0 ? 'red' : i === 6 ? 'blue' : '') + '">' + d.getDate() + '</b>' +
          (showLunar ? '<i>' + (l.leap ? '윤' : '') + l.month + '.' + l.day + '</i>' : '') +
          (names ? '<p class="red">' + names.map(esc).join('<br>') + '</p>' : '') + '</div>';
      }
      html += '</div>';
    }
    $('cal-title').textContent = y + '년 ' + (m + 1) + '월';
    $('cal-grid').innerHTML = html;
  }

  // 받아 둔 예보에서 지금 시각 이후만 남긴다. 인터넷이 끊겨도 지난 시각을 보여 주지 않는다.
  function hoursFrom(now) {
    var key = iso(now) + 'T' + pad(now.getHours()) + ':00';
    return weather.hours.filter(function (h) { return h.time >= key && has(h.temp); });
  }

  function drawWeather(now) {
    if (!weather) {
      $('wx-text').textContent = '날씨를 불러오는 중';
      return;
    }
    var d = describe(weather.code, weather.isDay), today = null;
    weather.days.forEach(function (x) { if (x.date === iso(now)) { today = x; } });
    $('wx-icon').innerHTML = icon(d[1]);
    $('wx-temp').textContent = deg(weather.temp);
    var line = d[0];
    if (has(weather.yesterday) && has(weather.temp)) {
      var diff = Math.round(weather.temp - weather.yesterday);
      line += diff === 0 ? ', 어제와 비슷해요' : ', 어제보다 ' + Math.abs(diff) + '° ' + (diff > 0 ? '높아요' : '낮아요');
    }
    $('wx-text').textContent = line;
    $('wx-sub').textContent = '체감 ' + deg(weather.feels) + (today ? ' · 최고 ' + deg(today.high) + ' · 최저 ' + deg(today.low) : '');
    $('side-wx').innerHTML = icon(d[1]) + '<strong>' + deg(weather.temp) + '</strong><span>' + d[0] + '</span>';

    $('days').innerHTML = weather.days.filter(function (x) { return x.date >= iso(now); }).map(function (x) {
      var dd = parseDay(x.date), i = dd.getDay();
      var cls = calendar.holidays[x.date] || i === 0 ? 'red' : i === 6 ? 'blue' : '';
      return '<div><div class="' + cls + '">' + (x.date === iso(now) ? '오늘' : DOW[i]) + '</div>' + icon(describe(x.code, true)[1]) +
        '<div class="rain">' + (has(x.rain) && x.rain >= 20 ? Math.round(x.rain) + '%' : '') + '</div>' +
        '<div class="num">' + deg(x.high) + '<span class="lo">' + deg(x.low) + '</span></div></div>';
    }).join('');

    var p10 = dust(weather.pm10, [30, 80, 150]), p25 = dust(weather.pm25, [15, 35, 75]);
    function hm(s) { return s ? s.slice(11, 16).replace(/^0/, '') : '-'; }
    $('facts').innerHTML = [
      ['미세먼지', p10[0], p10[1]], ['초미세먼지', p25[0], p25[1]],
      ['습도', has(weather.humidity) ? round(weather.humidity) + '%' : '-'],
      ['바람', has(weather.wind) ? weather.wind.toFixed(1) + ' m/s' : '-'],
      ['일출', hm(today && today.sunrise)], ['일몰', hm(today && today.sunset)]
    ].map(function (f) { return '<div><dt>' + f[0] + '</dt><dd class="' + (f[2] ? 'bad' : '') + '">' + f[1] + '</dd></div>'; }).join('');
    drawCurve(hoursFrom(now));
  }

  // 앞으로 24시간의 기온 곡선. 막대는 강수확률이다.
  function drawCurve(hs) {
    var box = $('curve'), W = box.clientWidth, H = box.clientHeight;
    if (!W || hs.length < 2) { box.innerHTML = ''; return; }
    var temps = hs.map(function (h) { return h.temp; });
    var lo = Math.min.apply(null, temps), hi = Math.max.apply(null, temps), span = Math.max(hi - lo, 4);
    var side = 40, base = H - 26, top = 66, floor = base - 26;
    function x(i) { return side + (W - side * 2) * i / (hs.length - 1); }
    function y(t) { return floor - (floor - top) * (t - lo) / span; }
    var s = '', path = '', step = W < 800 ? 4 : 3, bar = (W - side * 2) / (hs.length - 1) * .62;
    hs.forEach(function (h, i) {
      if (has(h.rain) && h.rain >= 20) {
        var bh = (base - top) * h.rain / 100;
        s += '<rect x="' + (x(i) - bar / 2).toFixed(1) + '" y="' + (base - bh).toFixed(1) + '" width="' + bar.toFixed(1) + '" height="' + bh.toFixed(1) + '" fill="var(--rain)" opacity=".28"/>';
      }
      path += (i ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(h.temp).toFixed(1);
    });
    s += '<path d="M0 ' + base + 'H' + W + '" stroke="var(--line)"/>';
    s += '<path d="' + path + '" fill="none" stroke="var(--hot)" stroke-width="3.5" stroke-linejoin="round" stroke-linecap="round"/>';
    hs.forEach(function (h, i) {
      if (i % step) { return; }
      var X = x(i).toFixed(1), Y = y(h.temp), hr = +h.time.slice(11, 13);
      s += '<circle cx="' + X + '" cy="' + Y.toFixed(1) + '" r="5" fill="var(--bg)" stroke="var(--hot)" stroke-width="3"/>' +
        '<text x="' + X + '" y="' + (Y - 14).toFixed(1) + '">' + deg(h.temp) + '</text>' +
        '<g transform="translate(' + (X - 16) + ' ' + (Y - 66).toFixed(1) + ')">' + icon(describe(h.code, h.isDay)[1], 'width="32" height="32"') + '</g>' +
        '<text class="t" x="' + X + '" y="' + (H - 5) + '">' + (i ? hourLabel(hr) : '지금') + '</text>';
      if (has(h.rain) && h.rain >= 20) { s += '<text class="r" x="' + X + '" y="' + (base - 7) + '">' + Math.round(h.rain) + '%</text>'; }
    });
    box.innerHTML = '<svg width="' + W + '" height="' + H + '">' + s + '</svg>';
  }

  // 해가 떠 있는 동안은 밝은 화면, 해가 지면 어두운 화면
  function drawTheme(now) {
    var rise = '07:00', set = '19:00', hm = pad(now.getHours()) + ':' + pad(now.getMinutes());
    if (weather) {
      weather.days.forEach(function (d) {
        if (d.date === iso(now) && d.sunrise && d.sunset) { rise = d.sunrise.slice(11, 16); set = d.sunset.slice(11, 16); }
      });
    }
    document.body.className = hm >= rise && hm < set ? 'day' : 'night';
  }

  function drawStatus() {
    var s = place ? place.name : '';
    if (place && has(place.utcOffset) && place.utcOffset !== 9 * 3600) { s += ' 현지 시각'; }
    if (weather) {
      var age = Math.floor((Date.now() - weather.fetchedAt) / 60000);
      s += ' · Open-Meteo';
      if (age >= 30) { s += ' · 날씨 갱신이 ' + (age < 120 ? age + '분' : Math.floor(age / 60) + '시간') + '째 멈춰 있어요'; }
    }
    $('status').textContent = s;
  }

  function drawAll() {
    var now = placeNow();
    drawTheme(now); drawClock(now); drawDate(now); drawCalendar(now); drawWeather(now); drawStatus(); drawPick();
  }

  /* ---------- 페이지 이동 ---------- */
  function show(page) {
    lastTouch = Date.now();
    $('page-home').hidden = page !== 'home';
    $('page-cal').hidden = page !== 'cal';
    $('page-map').hidden = page !== 'map';
    [].forEach.call(document.querySelectorAll('nav button'), function (b) {
      b.className = b.getAttribute('data-page') === page ? 'on' : '';
    });
    if (page !== 'map') { remember('page', page); }
    drawAll();
    if (page === 'map') { openMap(); }
  }
  function moveMonth(n) {
    lastTouch = Date.now();
    var now = placeNow(), v = view || new Date(now.getFullYear(), now.getMonth(), 1);
    view = n ? new Date(v.getFullYear(), v.getMonth() + n, 1) : null;
    drawCalendar(now);
  }

  [].forEach.call(document.querySelectorAll('nav button'), function (b) {
    b.addEventListener('click', function () { show(b.getAttribute('data-page')); });
  });
  $('cal-prev').addEventListener('click', function () { moveMonth(-1); });
  $('cal-next').addEventListener('click', function () { moveMonth(1); });
  $('cal-today').addEventListener('click', function () { moveMonth(0); });

  var from = null;
  document.addEventListener('touchstart', function (e) {
    lastTouch = Date.now();
    from = e.touches.length === 1 && !$('map').contains(e.target) ? [e.touches[0].clientX, e.touches[0].clientY] : null;
  }, { passive: true });
  document.addEventListener('touchmove', function (e) { if (!$('map').contains(e.target)) { e.preventDefault(); } }, { passive: false }); // 화면이 끌려 움직이는 것을 막는다
  document.addEventListener('touchend', function (e) {
    if (!from) { return; }
    var dx = e.changedTouches[0].clientX - from[0], dy = e.changedTouches[0].clientY - from[1];
    from = null;
    if (Math.abs(dx) > 70 && Math.abs(dx) > Math.abs(dy) * 1.5) { show(dx < 0 ? 'cal' : 'home'); }          // 좌우: 페이지
    else if (Math.abs(dy) > 70 && Math.abs(dy) > Math.abs(dx) * 1.5 && !$('page-cal').hidden) { moveMonth(dy < 0 ? 1 : -1); } // 위아래: 달
  });

  /* ---------- 지도에서 지역 고르기 ---------- */
  var map = null, marker = null, picked = null, pickState = '';

  function openMap() {
    if (!place) { return; }
    if (window.L) { startMap(); return; }
    pickState = 'loading'; drawPick();
    var css = document.createElement('link'), js = document.createElement('script');
    css.rel = 'stylesheet'; css.href = 'leaflet/leaflet.css';
    js.src = 'leaflet/leaflet.js';
    js.onload = function () { if (!$('page-map').hidden) { startMap(); } };
    js.onerror = function () { pickState = 'error'; drawPick(); };
    document.head.appendChild(css); document.head.appendChild(js);
  }
  function startMap() {
    var L = window.L, here = [place.lat, place.lon];
    if (!map) {
      map = L.map('map', { minZoom: 2, maxZoom: 14, worldCopyJump: true, maxBounds: [[-85, -Infinity], [85, Infinity]] });
      map.attributionControl.setPrefix(false);
      L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 14, attribution: '© OpenStreetMap contributors' }).addTo(map);
      marker = L.circleMarker(here, { radius: 12, weight: 5, color: '#cc4e14', fillColor: '#fff', fillOpacity: 1, interactive: false }).addTo(map);
      map.on('click', function (e) { pick(e.latlng.wrap()); });
    }
    picked = null; pickState = '';
    drawPick();
    map.invalidateSize();
    marker.setLatLng(here);
    map.setView(here, 8, { animate: false });
  }
  function pick(p) {
    lastTouch = Date.now();
    marker.setLatLng(p);
    picked = null; pickState = 'locating'; drawPick();
    var mine = pick.seq = (pick.seq || 0) + 1; // 연달아 누르면 마지막 응답만 쓴다
    var spot = { lat: +p.lat.toFixed(4), lon: +p.lng.toFixed(4) };
    function done(state, value) { if (mine === pick.seq) { picked = value; pickState = state; drawPick(); } }
    getJSON(Data.spotURL(spot), function (f) {
      function finish(r) {
        var n = Data.placeName(r, spot);
        done('', { name: n[0], region: n[1], lat: spot.lat, lon: spot.lon, utcOffset: f.utc_offset_seconds, temp: f.current && f.current.temperature_2m });
      }
      getJSON(Data.nameURL(spot), finish, function () { finish(null); });
    }, function () { done('error', null); });
  }
  function drawPick() {
    if ($('page-map').hidden) { return; }
    var html;
    if (picked) {
      html = '<h2>' + esc(picked.name) + '</h2><div class="sub">' + esc(picked.region) + '</div>' +
        '<div class="pick-time">' + clockHTML(localTime(picked.utcOffset)) + '</div><p class="pick-temp">' + deg(picked.temp) + '</p>';
    } else if (pickState === 'loading') { html = '<p>지도를 여는 중</p>'; }
    else if (pickState === 'locating') { html = '<p>지역을 확인하는 중</p>'; }
    else if (pickState === 'error') { html = '<p>지역 정보를 가져오지 못했어요. 인터넷 연결을 확인하고 지도를 다시 눌러 주세요.</p>'; }
    else { html = '<h2>' + esc(place ? place.name : '') + '</h2><div class="sub">지금 표시하는 지역</div><p>지도를 누르면 그곳의 날씨와 시각으로 바꿀 수 있어요.</p>'; }
    $('pick').innerHTML = html;
    $('pick-save').hidden = !picked;
  }
  $('pick-save').addEventListener('click', function () {
    if (!picked) { return; }
    place = { name: picked.name, lat: picked.lat, lon: picked.lon, utcOffset: picked.utcOffset };
    remember('place', place);
    picked = null;
    pick.seq++;
    clearWeather();
    show('home');
    loadWeather();
  });

  /* ---------- 주기 작업 ---------- */
  function clearWeather() {
    weather = null;
    ['wx-icon', 'wx-sub', 'side-wx', 'days', 'facts', 'curve'].forEach(function (id) { $(id).innerHTML = ''; });
    $('wx-temp').textContent = '-';
  }
  function loadWeather() {
    if (!place) { return; }
    var p = place;
    lastTry = Date.now();
    getJSON(Data.forecastURL(p), function (f) {
      var w = Data.weather(f, p, Date.now());
      if (p !== place) { return; } // 기다리는 사이 지역을 바꿨다
      if (!w) { weatherFailed(); return; }
      // 미세먼지는 별도 서비스라, 실패해도 나머지 날씨는 보여 준다.
      if (weather) { w.pm10 = weather.pm10; w.pm25 = weather.pm25; }
      useWeather(w);
      getJSON(Data.airURL(p), function (a) {
        if (p !== place || !a.current) { return; }
        w.pm10 = a.current.pm10; w.pm25 = a.current.pm2_5;
        useWeather(w);
      }, function () { if (p === place) { w.pm10 = w.pm25 = null; useWeather(w); } });
    }, function () { if (p === place) { weatherFailed(); } });
  }
  function useWeather(w) {
    weather = w;
    place.utcOffset = w.utcOffset; // 서머타임이 바뀌면 여기서 따라간다
    remember('weather', w);
    drawAll();
  }
  function weatherFailed() {
    if (!weather) { $('wx-text').textContent = '날씨를 가져오지 못했어요'; }
    drawStatus();
  }

  // 달력과 기본 설정. 고른 지역이 없으면 config.json의 지역을 쓴다.
  function loadFiles() {
    getJSON('config.json', function (c) {
      config = c;
      remember('config', c);
      if (!recall('place') && c.place && (!place || Data.placeId(place) !== Data.placeId(c.place))) {
        place = c.place;
        clearWeather();
        loadWeather();
      }
      getJSON('calendar.json', function (cal) {
        (c.extraHolidays || []).forEach(function (h) { cal.holidays[h.date] = (cal.holidays[h.date] || []).concat(h.name); });
        calendar = cal;
        remember('calendar', cal);
        drawAll();
      });
      drawAll();
    });
  }
  // 새 버전이 올라오면 스스로 새로고침한다. GitHub Pages는 배포할 때마다 Last-Modified가 바뀐다.
  function checkVersion() {
    var x = new XMLHttpRequest();
    x.open('GET', 'index.html');
    x.onload = function () {
      var v = x.status === 200 && x.getResponseHeader('Last-Modified');
      if (!v) { return; }
      if (version && version !== v) { location.reload(); }
      version = v;
    };
    x.send();
  }

  function tick() {
    var now = placeNow(), minute = iso(now) + now.getHours() + ':' + now.getMinutes();
    if (minute === lastMinute) { return; }
    lastMinute = minute;
    var idle = Date.now() - lastTouch > 180000; // 3분 동안 만지지 않으면 이번 달로, 지도는 홈으로
    if (idle) { view = null; }
    // 날씨는 10분마다, 실패했으면 2분마다 다시 받는다.
    var age = weather ? Date.now() - weather.fetchedAt : Infinity;
    if (age > 10 * 60000 && Date.now() - lastTry > 2 * 60000) { loadWeather(); }
    if (idle && !$('page-map').hidden) { show('home'); } else { drawAll(); }
  }

  config = recall('config') || config;
  calendar = recall('calendar') || calendar;
  place = recall('place') || config.place || null;
  weather = recall('weather');
  if (weather && (!place || weather.placeId !== Data.placeId(place))) { weather = null; }
  show(recall('page') === 'cal' ? 'cal' : 'home');
  loadFiles(); loadWeather(); checkVersion();
  setInterval(tick, 1000);
  setInterval(checkVersion, 30 * 60000);
  setInterval(loadFiles, 6 * 3600000);
  window.addEventListener('resize', drawAll);
  document.addEventListener('visibilitychange', function () {
    if (!document.hidden) { lastMinute = ''; tick(); checkVersion(); }
  });
  if ('serviceWorker' in navigator) { navigator.serviceWorker.register('sw.js').catch(function () { /* 없어도 동작한다 */ }); }
})();
