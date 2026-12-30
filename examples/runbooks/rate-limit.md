# Rate limiting and HTTP 429

Determine if the gateway key quota or the upstream provider generated HTTP 429. Respect Retry-After when supplied and reduce concurrent calls. Spread retries with jitter and monitor the remaining request budget.
