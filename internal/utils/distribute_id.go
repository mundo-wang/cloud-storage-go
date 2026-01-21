package utils

import "github.com/bwmarrin/snowflake"

var node *snowflake.Node

func init() {
	var err error
	node, err = snowflake.NewNode(1) // 初始化一次即可
	if err != nil {
		panic(err)
	}
}

func GenDistributeId() int64 {
	id := node.Generate()
	return id.Int64()
}
