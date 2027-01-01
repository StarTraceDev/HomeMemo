// 亲属关系推导和家谱布局。Kinship inference and tree layout.

/** 单向亲子关系按父母、子女排列，对称关系只用一种称谓。 */
export const roles = {
  parent: ['parentRole', 'childRole'],
  biological: ['biologicalParent', 'biologicalChild'],
  adoptive: ['adoptiveParent', 'adoptiveChild'],
  step: ['stepParent', 'stepChild'],
  foster: ['fosterParent', 'fosterChild'],
  spouse: ['spouse'],
  formerSpouse: ['formerSpouse'],
  sibling: ['sibling'],
  halfSibling: ['halfSibling'],
  unknown: ['unknownLink'],
} as const

/** 档案中的关系类型。 */
export type Kind = keyof typeof roles
/** 只使用业务层允许查看的关系端点。 */
export type Edge = { fromId: string, toId: string, status: 'confirmed' | 'uncertain', kind: Kind }
type Relative = { id: string, label: (typeof roles)[Kind][number] }

/** 不从姓氏、共同父母或其他亲属身份推断关系。 */
export function relatives(focus: string, links: Edge[], visible: Set<string>) {
  const parents: Relative[] = [], peers: Relative[] = [], children: Relative[] = []
  for (const link of links) {
    if (link.status !== 'confirmed' || !Object.hasOwn(roles, link.kind)) continue
    const forward = link.fromId === focus
    if (!forward && link.toId !== focus) continue
    const id = forward ? link.toId : link.fromId
    if (id === focus || !visible.has(id)) continue
    const labels = roles[link.kind]
    if (labels.length === 2) {
      if (forward) children.push({ id, label: labels[1] })
      else parents.push({ id, label: labels[0] })
    } else if (link.kind !== 'unknown') peers.push({ id, label: labels[0] })
  }
  return { parents, peers, children }
}

type Node = { id: string, depth: number, x: number, label?: Relative['label'], branch: Node[] }

/** 每次最多追溯四层。共同先人只排版一次，其他可见路径仍连到同一张卡。 */
export function layout(root: string, graph: Map<string, ReturnType<typeof relatives>>, expanded: Set<string>) {
  const start: Node = { id: root, depth: 0, x: 0, branch: [] }
  const nodes = [start]
  const byID = new Map([[root, start]])
  const edges: { child: Node, parent: Node }[] = []
  for (const child of nodes) {
    if (!expanded.has(child.id) || child.depth >= 4) continue
    const seen = new Set<string>()
    for (const { id, label } of graph.get(child.id)?.parents ?? []) {
      if (seen.has(id)) continue
      seen.add(id)
      let parent = byID.get(id)
      if (!parent) {
        parent = { id, label, depth: child.depth + 1, x: 0, branch: [] }
        nodes.push(parent)
        byID.set(id, parent)
        child.branch.push(parent)
      }
      if (parent.depth > child.depth) edges.push({ child, parent })
    }
  }
  let columns = 0
  function place(node: Node) {
    for (const p of node.branch) place(p)
    const first = node.branch[0], last = node.branch.at(-1)
    node.x = first && last ? (first.x + last.x) / 2 : columns++ + 0.5
  }
  place(start)
  return { nodes, edges, columns, depth: nodes.at(-1)?.depth ?? 0 }
}
