# ImagePullBackOff in Kubernetes

Read pod events for an incorrect image tag, registry timeout or missing imagePullSecrets. Check that the digest exists and the service account can use the registry secret. Redeploy the corrected reference and confirm the image pulls.
