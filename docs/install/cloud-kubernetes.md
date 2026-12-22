# EKS, GKE and AKS

> Not yet verified on these services.

Use the [Helm chart](kubernetes.md). Points to check:

- **Secret store.** The chart reads a Kubernetes Secret. To keep the key in AWS
  Secrets Manager, Google Secret Manager or Azure Key Vault, have a tool such as
  External Secrets Operator create that Secret.
- **Network.** The pod needs HTTPS to your AIdome. With a proxy, set it in
  `extraEnv` as `HTTPS_PROXY`.
- **Network policy.** `networkPolicy.enabled=true` only has an effect where the
  cluster enforces network policies.
- **Managed Prometheus.** Services that do not read `ServiceMonitor` objects
  have their own scrape resource; point it at port `metrics` of the Service.
