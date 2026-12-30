# Cluster DNS lookup failures

Run `nslookup kubernetes.default` inside the affected namespace. Inspect CoreDNS endpoints and logs. Verify network policies permit UDP and TCP port 53. Retry the service name with its namespace.
