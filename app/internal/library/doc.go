// Package library 是「音乐库与扫描」模块（08 系统设计 二节）：
// 文件夹增删、遍历与增量扫描（按 path 去重）、格式识别与跳过计数、
// 标签/封面/同名歌词读取（dhowden/tag）、失效标记。
//
// 对应 R01、R08、R09、R10、R14，业务逻辑在 P3-4 实现；本包目前只有包声明占位。
// 扫描结果经 internal/storage 的 tracks / library_folders 两张表落库。
package library
