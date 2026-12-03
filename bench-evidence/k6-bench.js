// Grit vs Laravel Go: paginated JSON read over 1,000 seeded contacts.
//
// Laravel's own published methodology, reused so the numbers are comparable to
// the ones they published for Laravel Rust: peak throughput is the busiest
// 10-second window with zero failed requests during a ramp, and latency is
// recorded at a steady rate.
//
// Two scenarios rather than one, because the out-of-the-box endpoints are not
// equivalent: Grit's generated route is staff-only behind JWT + an RBAC
// permission check, and the Laravel Go route I hand-wrote is open. Reporting
// only one of those would be a comparison of two different amounts of work.
import http from 'k6/http'
import { check } from 'k6'
import { Trend } from 'k6/metrics'

const TARGET = __ENV.TARGET
const TOKEN = __ENV.TOKEN || ''
const MODE = __ENV.MODE || 'ramp'

const latency = new Trend('read_latency', true)

export const options =
  MODE === 'steady'
    ? {
        // Latency and memory at a fixed arrival rate, as they measured it.
        scenarios: {
          steady: {
            executor: 'constant-arrival-rate',
            rate: 50,
            timeUnit: '1s',
            duration: '30s',
            preAllocatedVUs: 20,
            maxVUs: 100,
          },
        },
      }
    : {
        // A ramp to saturation. Shorter than their 20 minutes, and the report
        // says so: this is a 100-second ramp, not a 20-minute one.
        scenarios: {
          ramp: {
            executor: 'ramping-arrival-rate',
            startRate: 50,
            timeUnit: '1s',
            preAllocatedVUs: 50,
            maxVUs: 400,
            stages: [
              { target: 200, duration: '20s' },
              { target: 800, duration: '20s' },
              { target: 2000, duration: '20s' },
              { target: 4000, duration: '20s' },
              { target: 6000, duration: '20s' },
            ],
          },
        },
      }

export default function () {
  const params = TOKEN ? { headers: { Authorization: `Bearer ${TOKEN}` } } : {}
  const res = http.get(TARGET, params)
  latency.add(res.timings.duration)
  check(res, { 'status 200': (r) => r.status === 200 })
}
