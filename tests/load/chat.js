import http from 'k6/http';
import {check, sleep} from 'k6';

const model = __ENV.MODEL || 'mock-balanced';
const headers = {Authorization: 'Bearer ' + (__ENV.API_KEY || 'demo-key'), 'Content-Type': 'application/json'};
const base = 'http://gateway:8080/v1';

if (!['mock-balanced', 'mock-reliable'].includes(model)) {
  throw new Error('Load tests require a mock-only alias');
}

export function setup() {
  const res = http.get(base + '/models', {headers});
  if (res.status !== 200 || !res.json('data').some(item => item.id === model)) {
    throw new Error('Mock alias unavailable. Check the gateway key and start the gateway in demo mode.');
  }
}

export const options = {
  vus: Number(__ENV.VUS || 10), duration: __ENV.DURATION || '30s',
  thresholds: {checks: ['rate>=0.99']},
};

export default function () {
  const stream = __ITER % 2 === 0;
  const body = JSON.stringify({
    model, stream,
    messages: [{role: 'user', content: 'Status for ops@example.org'}],
  });
  const started = Date.now();
  const res = http.post(base + '/chat/completions', body, {headers});
  const ended = Date.now();
  const complete = check(res, {
    complete: r => r.status === 200 && r.body.includes('Mock response') && (!stream || r.body.trimEnd().endsWith('[DONE]')),
  });
  // Emit only timing and outcome, excluding the setup GET and manual probes.
  if (__ENV.OUTAGE_SAMPLES === '1') {
    console.log('outage_sample ' + JSON.stringify([started, ended, complete, res.timings.duration]));
  }
  if (__ENV.PAUSE) sleep(Number(__ENV.PAUSE));
}
