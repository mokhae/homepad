'use strict';
const test = require('node:test');
const assert = require('node:assert');
const Data = require('../docs/data.js');
const cal = require('../docs/calendar.json');
const place = { lat: 37.2411, lon: 127.1776 };

test('예보를 현재 시각부터 25개, 오늘부터의 일별 예보로 바꾼다', () => {
  const time = [], temp = [];
  for (let i = 0; i < 72; i++) { time.push(new Date(Date.UTC(2026, 11, 26, i)).toISOString().slice(0, 16)); temp.push(i); }
  const w = Data.weather({
    utc_offset_seconds: 32400,
    current: { time: '2026-12-27T09:45', temperature_2m: -2.5, is_day: 1 },
    hourly: { time, temperature_2m: temp },
    daily: { time: ['2026-12-26', '2026-12-27', '2026-12-28'], temperature_2m_max: [1, 2, null] }
  }, place, 5);
  assert.equal(w.hours.length, 25);
  assert.equal(w.hours[0].time, '2026-12-27T09:00');
  assert.equal(w.hours[0].temp, 33);
  assert.equal(w.yesterday, 9);
  assert.equal(w.hours[0].rain, null);
  assert.deepEqual(w.days.map(d => [d.date, d.high]), [['2026-12-27', 2], ['2026-12-28', null]]);
  assert.equal(w.placeId, '37.2411,127.1776');
});

test('쓸 수 없는 응답은 null', () => {
  assert.equal(Data.weather({ error: true }, place, 0), null);
  assert.equal(Data.weather({ current: { time: '2026-12-27T09:00' }, hourly: { time: [] }, daily: { time: [] } }, place, 0), null);
});

test('지명', () => {
  assert.deepEqual(Data.placeName({ address: { borough: '처인구', city: '용인시', province: '경기도', country: '대한민국' } }, place), ['용인시', '경기도, 대한민국']);
  assert.deepEqual(Data.placeName({ error: 'Unable to geocode' }, { lat: 0, lon: -10.5 }), ['0.00, -10.50', '']);
  assert.deepEqual(Data.placeName(null, { lat: 0, lon: 0 }), ['0.00, 0.00', '']);
});

test('2027년 대체공휴일', () => {
  ['2027-02-09', '2027-05-03', '2027-07-19', '2027-08-16', '2027-10-04', '2027-10-11', '2027-12-27'].forEach(d => {
    assert.match(cal.holidays[d][0], /대체공휴일/);
  });
});
