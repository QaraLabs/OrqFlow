package orqgraph

func (d WorkflowDefinition) BlockMap() map[string]BlockSpec {
	items := make(map[string]BlockSpec, len(d.Blocks))
	for _, block := range d.Blocks {
		items[block.ID] = block
	}
	return items
}

func (d WorkflowDefinition) StartBlock() BlockSpec {
	for _, block := range d.Blocks {
		if block.Kind == BlockKindStart && block.ParentID == "" {
			return block
		}
	}
	return BlockSpec{}
}
