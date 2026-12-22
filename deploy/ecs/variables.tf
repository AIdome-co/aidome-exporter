variable "name" {
  description = "Name of the service and of what belongs to it."
  type        = string
  default     = "aidome-exporter"
}

variable "cluster_arn" {
  description = "The ECS cluster to run in."
  type        = string
}

variable "vpc_id" {
  description = "VPC of the service."
  type        = string
}

variable "subnet_ids" {
  description = "Subnets of the task. They need a route to AIdome and to the image registry."
  type        = list(string)
}

variable "assign_public_ip" {
  description = "Give the task a public address. Only for public subnets without a NAT gateway."
  type        = bool
  default     = false
}

variable "aidome_url" {
  description = "Your AIdome address."
  type        = string

  validation {
    condition     = startswith(var.aidome_url, "https://")
    error_message = "aidome_url must start with https://."
  }
}

variable "key_secret_arn" {
  description = "Secrets Manager secret or SSM SecureString parameter holding the organization key as plain text."
  type        = string

  validation {
    condition     = can(regex("^arn:aws[a-z-]*:(secretsmanager|ssm):", var.key_secret_arn))
    error_message = "key_secret_arn must be a Secrets Manager or SSM parameter ARN. Do not put the key itself here."
  }
}

variable "key_kms_key_arn" {
  description = "KMS key of the secret, when it does not use the AWS managed key."
  type        = string
  default     = null
}

variable "image" {
  description = "Image to run. Mirror it to ECR if the tasks cannot reach ghcr.io."
  type        = string
  default     = "ghcr.io/aidome-co/aidome-exporter:0.1.0" # x-release-please-version
}

variable "repository_credentials_secret_arn" {
  description = "Secret with registry credentials, for a private image."
  type        = string
  default     = null
}

variable "allowed_security_group_ids" {
  description = "Security groups that may scrape the exporter, such as Prometheus."
  type        = list(string)
  default     = []
}

variable "service_discovery_namespace_id" {
  description = "Cloud Map private DNS namespace to register in, so Prometheus can find the task."
  type        = string
  default     = null
}

variable "cpu" {
  description = "Task CPU units."
  type        = number
  default     = 256
}

variable "memory" {
  description = "Task memory in MiB."
  type        = number
  default     = 512
}

variable "cpu_architecture" {
  description = "X86_64 or ARM64."
  type        = string
  default     = "X86_64"
}

variable "log_retention_days" {
  description = "How long logs are kept."
  type        = number
  default     = 30
}

variable "tags" {
  description = "Tags for every resource."
  type        = map(string)
  default     = {}
}
