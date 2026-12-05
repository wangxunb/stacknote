-- 管理员官方回复：复用 comments 表，is_admin 标记官方回复，直接免审核发布
-- 迁移执行器对「列/索引已存在」的重复 DDL 是容错的（见 database/init.go），
-- 因此中途失败后重跑不会卡住启动。
ALTER TABLE comments
  ADD COLUMN is_admin TINYINT(1) NOT NULL DEFAULT 0 AFTER status,
  ADD INDEX idx_comments_admin (tutorial_id, is_admin);
