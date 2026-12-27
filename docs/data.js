/* 외부 서비스의 주소와 응답 변환. 화면과 무관해서 node로 시험할 수 있다. (ES5) */
(function (root) {
  'use strict';

  function has(v) { return v !== null && v !== undefined; }
  function at(list, i) { return list && has(list[i]) ? list[i] : null; }
  function coord(p) { return 'latitude=' + (+p.lat).toFixed(4) + '&longitude=' + (+p.lon).toFixed(4); }

  var Data = {
    placeId: function (p) { return (+p.lat).toFixed(4) + ',' + (+p.lon).toFixed(4); },

    forecastURL: function (p) {
      return 'https://api.open-meteo.com/v1/forecast?' + coord(p) +
        '&timezone=auto&wind_speed_unit=ms&past_days=1&forecast_days=7' +
        '&current=temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,weather_code,is_day' +
        '&hourly=temperature_2m,weather_code,precipitation_probability,is_day' +
        '&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunrise,sunset';
    },
    airURL: function (p) { return 'https://air-quality-api.open-meteo.com/v1/air-quality?' + coord(p) + '&current=pm10,pm2_5'; },
    spotURL: function (p) { return 'https://api.open-meteo.com/v1/forecast?' + coord(p) + '&timezone=auto&current=temperature_2m'; },
    nameURL: function (p) {
      return 'https://nominatim.openstreetmap.org/reverse?format=jsonv2&zoom=10&accept-language=ko&lat=' + (+p.lat).toFixed(4) + '&lon=' + (+p.lon).toFixed(4);
    },

    // 예보 응답 → 화면용 날씨. 쓸 수 없는 응답이면 null
    weather: function (f, place, fetchedAt) {
      var c = f && f.current, h = f && f.hourly, d = f && f.daily;
      if (!c || !c.time || !h || !h.time || !d || !d.time) { return null; }
      var start = h.time.indexOf(c.time.slice(0, 13) + ':00');
      if (start < 0) { return null; }
      var w = {
        placeId: Data.placeId(place), fetchedAt: fetchedAt, utcOffset: f.utc_offset_seconds,
        temp: c.temperature_2m, feels: c.apparent_temperature, humidity: c.relative_humidity_2m, wind: c.wind_speed_10m,
        code: c.weather_code, isDay: c.is_day === 1, yesterday: at(h.temperature_2m, start - 24), // 어제 같은 시각
        pm10: null, pm25: null, hours: [], days: []
      };
      for (var i = start; i < h.time.length && i <= start + 24; i++) {
        w.hours.push({ time: h.time[i], temp: at(h.temperature_2m, i), code: at(h.weather_code, i), rain: at(h.precipitation_probability, i), isDay: at(h.is_day, i) === 1 });
      }
      for (i = 0; i < d.time.length; i++) {
        if (d.time[i] >= c.time.slice(0, 10)) {
          w.days.push({ date: d.time[i], code: at(d.weather_code, i), high: at(d.temperature_2m_max, i), low: at(d.temperature_2m_min, i),
            rain: at(d.precipitation_probability_max, i), sunrise: at(d.sunrise, i), sunset: at(d.sunset, i) });
        }
      }
      return w;
    },

    // 지명 응답 → [이름, 상위 지역]. 바다처럼 지명이 없으면 좌표를 이름으로 쓴다.
    placeName: function (r, p) {
      var a = (r && r.address) || {}, name = '', parts = [];
      ['city', 'town', 'municipality', 'county', 'village', 'province', 'state', 'country'].forEach(function (k) { name = name || a[k] || ''; });
      ['province', 'state', 'country'].forEach(function (k) { if (a[k] && a[k] !== name) { parts.push(a[k]); } });
      return [name || (+p.lat).toFixed(2) + ', ' + (+p.lon).toFixed(2), parts.join(', ')];
    }
  };

  if (typeof module !== 'undefined') { module.exports = Data; } else { root.Data = Data; }
})(this);
