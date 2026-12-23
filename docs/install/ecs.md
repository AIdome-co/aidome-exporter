# AWS ECS (Fargate)

> The Terraform is checked in CI with a mocked AWS provider. It is not yet
> verified on a real account.

Store the key as plain text in Secrets Manager or as an SSM `SecureString`.

## Terraform

```hcl
module "aidome_exporter" {
  source = "git::https://github.com/AIdome-co/aidome-exporter.git//deploy/ecs?ref=vVERSION"

  cluster_arn    = aws_ecs_cluster.monitoring.arn
  vpc_id         = var.vpc_id
  subnet_ids     = var.private_subnet_ids
  aidome_url     = "https://aidome.example.com"
  key_secret_arn = aws_secretsmanager_secret.aidome_key.arn

  allowed_security_group_ids     = [aws_security_group.prometheus.id]
  service_discovery_namespace_id = aws_service_discovery_private_dns_namespace.this.id
}
```

All inputs are in [`variables.tf`](../../deploy/ecs/variables.tf).

## Without Terraform

Fill in [`task-definition.json`](../../deploy/ecs/task-definition.json), create
the execution role and log group it names, register it, and create a service
with a desired count of 1.

## Points to check

- The task needs a route to AIdome and to the image registry, through a NAT
  gateway or a public address.
- To use the Quay.io mirror once the release is available there, set `image`
  to `quay.io/aidome/aidome-exporter:VERSION` (without a leading `v`).
- To use ECR, copy the image there and set `image`. The execution role then gets
  pull rights on that repository.
- The key is read when the task starts. After rotating it, run
  `aws ecs update-service --force-new-deployment`.
