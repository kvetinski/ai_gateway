"""Run the real Make targets with only stand-in infrastructure tools on PATH."""
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
TOOLS = r"""#!/bin/sh
command="${0##*/} $*"
echo "$command" >> calls
case "$command" in
  "docker compose ps --all --quiet gateway") echo "$GATEWAY" ;;
  "docker compose -f compose.yaml --profile load config --format json")
    echo '{"name":"demo","volumes":{"data":{"name":"demo_data"},"models":{"name":"demo_models"}}}' ;;
  "docker ps --all --quiet --filter label=io.x-k8s.kind.cluster=ai-gateway") echo "$NODE" ;;
  "docker ps --all --filter label=com.docker.compose.project=demo "*) echo "${DIRECTORY:-$PWD}" ;;
  "docker volume ls "*) echo "demo_models $OWNER" ;;
  "docker image ls "*) printf '%s\n' "$IMAGES" ;;
  "kubectl --kubeconfig $PWD/reports/kubeconfig config current-context") echo "$CONTEXT" ;;
  "terraform -chdir=deployments/terraform workspace show") echo "${WORKSPACE:-default}" ;;
  "terraform -chdir=deployments/terraform state list") echo "$RESOURCES" ;;
  "terraform -chdir=deployments/terraform destroy "*) exit "${FAIL_DESTROY:-0}" ;;
esac
"""
DESTROY = "terraform -chdir=deployments/terraform destroy -input=false -auto-approve"
CLEAN = "docker compose -f compose.yaml --profile load -p demo down --volumes"


class MakeTargets(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        for path in ("Makefile", "deployments/lifecycle.py"):
            (self.root / path).parent.mkdir(exist_ok=True)
            shutil.copy(ROOT / path, self.root / path)
        for path in ("reports/kubeconfig", "deployments/terraform/terraform.tfstate", "tests/e2e/wait_ready.py"):
            (self.root / path).parent.mkdir(parents=True, exist_ok=True)
            (self.root / path).touch()
        (self.root / "tests/e2e/wait_ready.py").write_text("print('readiness checked')\n")
        binary = self.root / "bin"
        binary.mkdir()
        for tool in ("docker", "kind", "kubectl", "terraform"):
            (binary / tool).write_text(TOOLS)
            (binary / tool).chmod(0o755)
        for tool in ("make", "awk"):
            (binary / tool).symlink_to(shutil.which(tool))
        (binary / "python3").symlink_to(sys.executable)
        self.env = dict(PATH=str(binary), NODE="node", CONTEXT="kind-ai-gateway", GATEWAY="gateway",
                        RESOURCES="helm_release.monitoring", OWNER="demo",
                        IMAGES="unrelated:dev\naig-gateway:dev\naig-ai:dev\npgvector/pgvector:pg16")
        self.delete = f"kind delete cluster --name ai-gateway --kubeconfig {self.root}/reports/kubeconfig"

    def invoke(self, target, answer="", success=True, **env):
        log = self.root / "calls"
        log.write_text("")
        result = subprocess.run(["make", "--no-print-directory", target], cwd=self.root,
                                env={**self.env, **env}, input=answer, text=True, timeout=10,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        self.assertEqual(result.returncode == 0, success, result.stdout)
        self.calls = log.read_text().splitlines()
        self.changes = [line for line in self.calls if any(
            word in line.split() for word in ("stop", "restart", "down", "destroy", "delete", "rm", "prune")
        )]
        return result.stdout

    def test_help_lists_cleanup_scopes_without_querying_infrastructure(self):
        help_text = self.invoke("help")
        for target in ("stop", "restart", "status", "down", "infra-down", "kind-down", "clean", "clean-all"):
            self.assertIn(f"make {target} ", help_text)
        self.assertFalse(self.calls)

    def test_compose_controls_keep_data(self):
        self.invoke("stop")
        self.assertEqual(self.calls, ["docker compose --profile load stop"])
        self.assertIn("readiness checked", self.invoke("restart"))
        self.assertEqual(self.changes, ["docker compose restart"])
        self.invoke("down")
        self.assertEqual(self.calls, ["docker compose --profile load down"])
        self.assertIn("make up", self.invoke("restart", GATEWAY="", success=False))
        self.assertFalse(self.changes)

    def test_status_is_read_only(self):
        self.invoke("status")
        self.assertIn("docker compose --profile load ps --all", self.calls)
        self.assertIn("--context kind-ai-gateway", self.calls[-1])
        self.assertTrue(self.calls[-1].endswith("-n ai-gateway get pods"))
        self.assertFalse(self.changes)
        self.assertIn("absent", self.invoke("status", NODE=""))
        self.assertFalse(any("kubectl" in call for call in self.calls))

    def test_confirmation_is_required_for_each_destructive_target(self):
        for target, answer in (("clean", ""), ("clean-all", "clean\n"), ("infra-down", "\n"), ("kind-down", "yes\n")):
            with self.subTest(target=target):
                self.assertIn("Cancelled", self.invoke(target, answer, success=False))
                self.assertFalse(self.changes)

    def test_separate_cleanup_scopes(self):
        self.invoke("clean", "clean\n")
        self.assertEqual(self.changes, [CLEAN])
        self.invoke("infra-down", "infra-down\n")
        self.assertEqual(self.changes, [DESTROY])
        self.invoke("kind-down", "kind-down\n")
        self.assertEqual(self.changes, [DESTROY, self.delete])

    def test_complete_cleanup_order_and_image_allowlist(self):
        self.invoke("clean-all", "clean-all\n")
        self.assertEqual(self.changes, [DESTROY, self.delete, CLEAN, "docker image rm aig-gateway:dev",
                                        "docker image rm aig-ai:dev"])

    def test_missing_layers(self):
        self.invoke("clean-all", "clean-all\n", NODE="", IMAGES="")
        self.assertEqual(self.changes, [CLEAN])
        self.invoke("infra-down", RESOURCES="")
        self.assertFalse(self.changes)
        (self.root / "deployments/terraform/terraform.tfstate").unlink()
        self.invoke("kind-down", "kind-down\n")
        self.assertEqual(self.changes, [self.delete])

    def test_preflight_rejects_unrelated_resources_before_any_changes(self):
        for override in (dict(CONTEXT="other"), dict(WORKSPACE="other"), dict(RESOURCES="other"),
                         dict(OWNER="other"), dict(DIRECTORY="/other")):
            with self.subTest(override=override):
                self.invoke("clean-all", "clean-all\n", success=False, **override)
                self.assertFalse(self.changes)

    def test_failed_destroy_keeps_cluster_and_compose_intact(self):
        self.invoke("clean-all", "clean-all\n", FAIL_DESTROY="1", success=False)
        self.assertEqual(self.changes, [DESTROY])
