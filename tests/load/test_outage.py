import json
import unittest
from unittest.mock import Mock, patch

import outage


def sample(start, end, ok=True):
    return "outage_sample " + json.dumps([start, end, ok, end - start]) + "\n"


def measure(*rows):
    log = "".join(rows) + f"    checks_total............: {len(rows)}\n"
    return outage.measure(log, {"inject": 100, "active": 105, "clear": 200, "recovered": 300})


class OutageTests(unittest.TestCase):
    @patch("outage.time.sleep")
    def test_waits_for_successful_chat(self, sleep):
        process = Mock()
        process.poll.return_value = None
        path = Mock()
        path.read_text.side_effect = [
            "pulling k6\n",
            sample(10, 20, False),
            "outage_sample [30,",
            sample(30, 40),
        ]
        outage.wait_for_traffic(process, path)
        self.assertEqual(sleep.call_count, 3)

    def test_early_exit_and_no_traffic(self):
        process = Mock()
        process.poll.return_value = 1
        with self.assertRaisesRegex(RuntimeError, "exited"):
            outage.wait_for_traffic(process, Mock())
        with self.assertRaisesRegex(RuntimeError, "timeout"):
            outage.wait_for_traffic(process, Mock(), timeout=0)

    def test_stable_windows_exclude_boundary_and_cooldown(self):
        report = measure(sample(10, 25), sample(98, 110), sample(120, 135),
                         sample(195, 208), sample(220, 240), sample(320, 330))
        outage.validate(report)
        self.assertEqual(report["overall"]["total"], 6)
        self.assertEqual(report["phases"]["transition"]["total"], 3)
        self.assertEqual(report["phases"]["during"],
                         {"total": 1, "passed": 1, "rate": 1.0, "p95_ms": 15})

    def test_no_overlap_fails_even_with_perfect_total(self):
        report = measure(sample(10, 20), sample(90, 201), sample(330, 340))
        with self.assertRaisesRegex(RuntimeError, "during"):
            outage.validate(report)

    def test_bad_window_cannot_hide_in_good_overall_rate(self):
        report = measure(*([sample(1, 2)] * 100), sample(109, 140, False), sample(310, 320))
        self.assertGreater(report["overall"]["rate"], 0.99)
        with self.assertRaisesRegex(RuntimeError, "during"):
            outage.validate(report)

    def test_missing_sample_fails(self):
        with self.assertRaisesRegex(RuntimeError, "Missing k6 samples"):
            outage.measure(sample(10, 20) + "checks_total...: 2\n", {})
