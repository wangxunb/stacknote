-- 文章目录显示控制：0=不显示，2=仅一级标题(h2)，3=两级(h2+h3，默认沿用现有行为)
ALTER TABLE tutorials
  ADD COLUMN toc_depth TINYINT UNSIGNED NOT NULL DEFAULT 3 AFTER is_featured;
