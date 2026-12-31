"""Inspect the local demo and confirm the complete teardown plan before running it."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]
CLUSTER = "ai-gateway"
KUBEFILE = str(ROOT / "reports/kubeconfig")
KUBECTL = ["kubectl", "--kubeconfig", KUBEFILE]
TERRAFORM = ["terraform", "-chdir=deployments/terraform"]
COMPOSE = ["docker", "compose", "-f", "compose.yaml", "--profile", "load"]
IMAGES = ("aig-gateway:dev", "aig-ai:dev")


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def cluster_present():
    nodes = output("docker", "ps", "--all", "--quiet", "--filter",
                   f"label=io.x-k8s.kind.cluster={CLUSTER}")
    if not nodes:
        print(f"kind cluster {CLUSTER} is absent.")
        return False
    if not Path(KUBEFILE).is_file() or output(*KUBECTL, "config", "current-context") != f"kind-{CLUSTER}":
        sys.exit(f"Expected context kind-{CLUSTER} in reports/kubeconfig. Check the local cluster.")
    return True


def cluster_actions(delete_cluster):
    if not cluster_present():
        return []
    if delete_cluster and not shutil.which("kind"):
        sys.exit("Install kind to remove the local cluster.")
    actions = []
    terraform = Path("deployments/terraform")
    if (terraform / "terraform.tfstate").is_file() or (terraform / ".terraform/environment").is_file():
        if output(*TERRAFORM, "workspace", "show") != "default":
            sys.exit("Expected the default Terraform workspace. Check deployments/terraform.")
        resources = output(*TERRAFORM, "state", "list")
        if resources and resources != "helm_release.monitoring":
            sys.exit("Unexpected Terraform resources. Review the local state before teardown.")
        if resources:
            actions.append(("Destroy Terraform monitoring on ai-gateway",
                            TERRAFORM + ["destroy", "-input=false", "-auto-approve"]))
    if delete_cluster:
        actions.append(("Delete kind cluster ai-gateway, including its database and logs",
                        ["kind", "delete", "cluster", "--name", CLUSTER, "--kubeconfig", KUBEFILE]))
    return actions


def compose_action():
    config = json.loads(output(*COMPOSE, "config", "--format", "json"))
    project = config["name"]
    # A reused project name must not remove another checkout's containers or data.
    directories = output("docker", "ps", "--all", "--filter", f"label=com.docker.compose.project={project}",
                         "--format", '{{.Label "com.docker.compose.project.working_dir"}}')
    if any(Path(directory).resolve() != Path.cwd() for directory in directories.splitlines()):
        sys.exit(f"Compose project {project} has containers from another directory.")
    volumes = config["volumes"]
    names = {f"{project}_data", f"{project}_models"}
    if {v["name"] for v in volumes.values()} != names or any(v.get("external") for v in volumes.values()):
        sys.exit("Refusing to remove custom or external volumes.")
    owners = output("docker", "volume", "ls", "--format", '{{.Name}} {{.Label "com.docker.compose.project"}}')
    for line in owners.splitlines():
        name, _, owner = line.partition(" ")
        if name in names and owner != project:
            sys.exit(f"Volume {name} does not belong to Compose project {project}.")
    return (f"Remove Compose project {project}, including PostgreSQL data and downloaded Ollama models",
            COMPOSE + ["-p", project, "down", "--volumes"])


def main(target):
    os.chdir(ROOT)
    # Use the same Docker provider whose node labels we checked.
    os.environ["KIND_EXPERIMENTAL_PROVIDER"] = "docker"
    if target == "status":
        if cluster_present():
            print(f"kind cluster {CLUSTER}", flush=True)
            subprocess.run(KUBECTL + ["--context", f"kind-{CLUSTER}", "--request-timeout=5s",
                                      "-n", CLUSTER, "get", "pods"], check=True)
        return

    actions = []
    if target in ("infra-down", "kind-down", "clean-all"):
        actions.extend(cluster_actions(target != "infra-down"))
    if target in ("clean", "clean-all"):
        actions.append(compose_action())
    if target == "clean-all":
        tags = output("docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}").splitlines()
        for tag in IMAGES:
            if tag in tags:
                actions.append((f"Remove local image {tag}", ["docker", "image", "rm", tag]))

    if not actions:
        print("Nothing to remove.")
        return
    for description, _ in actions:
        print(f"  - {description}")
    print(f"Type {target} to confirm, or press Enter to cancel: ", end="", flush=True)
    if sys.stdin.readline().strip() != target:
        sys.exit("Cancelled. No changes made.")
    for _, command in actions:
        subprocess.run(command, check=True)


if __name__ == "__main__":
    try:
        main(sys.argv[1])
    except (OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
