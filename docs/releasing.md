# Releasing

Merging the release pull request creates the tag and the GitHub release, then
publishes the files, the image and the Helm chart to `ghcr.io`. That needs no
settings: it uses the token GitHub gives each workflow run.

## Other places

The "Mirror release" workflow copies a release further. Each target is off until
its settings exist under **Settings → Secrets and variables → Actions**.

| Target | Variables | Secret |
| --- | --- | --- |
| Docker Hub | `DOCKERHUB_USERNAME`; `DOCKERHUB_NAMESPACE` if the image belongs to an organization | `DOCKERHUB_TOKEN` |
| Quay.io | `QUAY_USERNAME` (the robot account); `QUAY_NAMESPACE` if it differs from the part before `+` | `QUAY_TOKEN` |
| Amazon ECR Public | `AWS_ROLE_ARN`, `ECR_PUBLIC_ALIAS` | |
| apt and yum (Cloudsmith) | `CLOUDSMITH_REPOSITORY`, as `owner/repository` | `CLOUDSMITH_API_KEY` |
| Artifact Hub | `ARTIFACTHUB_REPOSITORY_ID` | |

Before turning a target on:

- **Docker Hub and Quay.io:** create the `aidome-exporter` repository, public,
  and a token that can write to it. The Quay.io mirror is
  `quay.io/aidome/aidome-exporter`; `QUAY_NAMESPACE` can be omitted when the
  robot username starts with `aidome+`.
- **Cloudsmith:** use the public open-source repository
  `aidome/aidome-exporter-oss` as `CLOUDSMITH_REPOSITORY`, and a service account
  API key with Write access to that repository as `CLOUDSMITH_API_KEY`.
- **Amazon ECR Public:** create the `aidome-exporter` repository, and an IAM role
  that trusts GitHub's OpenID Connect provider for this subject only:
  `repo:AIdome-co@218230882/aidome-exporter@1500469020:ref:refs/heads/main`.
  The numbers are the organization and repository IDs, which GitHub
  [adds to the subject](https://docs.github.com/en/actions/reference/security/oidc#immutable-subject-claims)
  of newer repositories; a fork has its own. Allow the role to push to that
  repository (`sts:GetServiceBearerToken` and
  `ecr-public:GetAuthorizationToken` are needed to sign in).
- **Artifact Hub:** add a Helm repository with the URL
  `oci://ghcr.io/aidome-co/charts/aidome-exporter`, and copy its ID. The chart
  package on `ghcr.io` must be public.

To publish an existing release to a target added later, run "Mirror release"
from the Actions tab with its tag.

## First release

- Make the repository public first. While it is private, the release skips
  signatures, the SBOM and build provenance.
- Enable Dependency graph under **Settings → Advanced Security** so the
  Dependency review check can run. Do not bypass the check if the graph is off.
- With the built-in `GITHUB_TOKEN`, the Release Please pull request may wait
  for workflow approval. Bring the release PR up to date with `main`, approve
  the workflows to run, and wait for CI and the required review before merging.
- Verify the organization permits GHCR package creation. The publish job uses
  `GITHUB_TOKEN` with `packages: write`; no separate registry token is needed.
- After the release, make both GHCR packages public:
  `ghcr.io/aidome-co/aidome-exporter` and
  `ghcr.io/aidome-co/charts/aidome-exporter`. Verify an anonymous image pull
  and Helm chart pull for the release version (without the leading `v`).
