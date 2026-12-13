import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
GUIDE = ROOT / "docs/qualification/AGENT-2506-x1-x4.md"


class Agent2506ExamplesTest(unittest.TestCase):
    def test_guide_covers_modes_and_replay_contract(self):
        text = GUIDE.read_text(encoding="utf-8")
        for required in (
            "maurice.search",
            "maurice.explain",
            "maurice.execute",
            "graph_id", "result.validated", "result.business", "external_clients.py",
            "inception_tasks_capabilities",
            "inception_tasks_cancel",
            "expected_plan_hash",
            "idempotency_key",
            "awaiting_approval",
            "sequence",
            "structured_content",
            "scripts/agentjob-qualification/delegation.py",
            "scripts/agentjob-qualification/campaign.py",
        ):
            self.assertIn(required, text)

    def test_guide_does_not_contain_credentials(self):
        text = GUIDE.read_text(encoding="utf-8")
        self.assertNotIn("MAURICE_APP_KEY=", text)
        self.assertNotIn("X-API-Key:", text)
        self.assertNotIn("BEGIN PRIVATE KEY", text)


if __name__ == "__main__":
    unittest.main()
