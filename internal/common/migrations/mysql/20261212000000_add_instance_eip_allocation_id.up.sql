-- add fixed public IP allocation ID to active and historical instances
ALTER TABLE `instances`
  ADD COLUMN `eip_allocation_id` varchar(191) NULL AFTER `ip`;
