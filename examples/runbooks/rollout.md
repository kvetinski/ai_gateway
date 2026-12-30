# Stalled deployment rollout

Use `kubectl rollout status deployment/NAME` and inspect the newest ReplicaSet. Compare ready replicas with maxUnavailable and remaining scheduling capacity. Revert the problematic revision if needed and confirm the rollout completes.
