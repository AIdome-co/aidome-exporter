output "service_name" {
  description = "Name of the ECS service."
  value       = aws_ecs_service.this.name
}

output "security_group_id" {
  description = "Security group of the exporter."
  value       = aws_security_group.this.id
}

output "log_group_name" {
  description = "Where the logs go."
  value       = aws_cloudwatch_log_group.this.name
}
