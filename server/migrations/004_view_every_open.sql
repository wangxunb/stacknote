-- 阅读计数改为每次打开都 +1：去掉按访客去重的主键，改用自增 id，
-- 每次访问记录一行，后台每日图表统计的语义变为「访问次数」。
-- 迁移可能因进程中断而半完成，这里先用 information_schema 判断再执行动态 DDL，
-- 保证重复执行不会因「列/主键已存在」而卡住启动。
SET @has_view_id := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'tutorial_views' AND COLUMN_NAME = 'id'
);
SET @migrate_views := IF(@has_view_id = 0,
  'ALTER TABLE tutorial_views DROP PRIMARY KEY, ADD COLUMN id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY FIRST, ADD INDEX idx_tutorial_views_tutorial (tutorial_id)',
  'DO 0');
PREPARE migrate_views_stmt FROM @migrate_views;
EXECUTE migrate_views_stmt;
DEALLOCATE PREPARE migrate_views_stmt;
