import http from 'k6/http';
import {check, sleep} from 'k6';

export const options = {
  vus: Number(__ENV.VUS || 10), duration: __ENV.DURATION || '30s',
  thresholds: {checks: ['rate>=0.99']},
};

export default function () {
  const stream = __ITER % 2 === 0;
  const body = JSON.stringify({
    model: __ENV.MODEL || 'balanced', stream,
    messages: [{role: 'user', content: 'Status for ops@example.org'}],
  });
  const res = http.post('http://gateway:8080/v1/chat/completions', body, {
    headers: {Authorization: 'Bearer ' + (__ENV.API_KEY || 'demo-key'), 'Content-Type': 'application/json'},
  });
  check(res, {complete: r => r.status === 200 && r.body.includes(stream ? '[DONE]' : 'Mock response')});
  if (__ENV.PAUSE) sleep(Number(__ENV.PAUSE));
}
