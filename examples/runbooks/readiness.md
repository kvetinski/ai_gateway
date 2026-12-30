# Kubernetes readiness probe failures

Run `kubectl describe pod POD` and compare the readiness probe port and path with the container listener. Check `/readyz` from inside the cluster. Restore required dependencies and verify the Service has ready endpoints.
