// 五代家谱与亲属导航测试。Family tree and relative navigation tests.

import { expect, test } from 'vitest'
import { relatives, layout, type Edge } from './kinship'

const names = ['me', 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'older', 'sib', 'kid']
const ids = new Set(names)
const link = (fromId: string, toId: string, kind: Edge['kind'] = 'parent'): Edge =>
  ({ fromId, toId, kind, status: 'confirmed' })

test('both lines span five generations and collapsing cannot disclose excluded people', () => {
  const links = [link('a', 'me'), link('b', 'me'), link('c', 'a'), link('d', 'b'),
    link('e', 'c'), link('f', 'd'), link('g', 'e'), link('h', 'f'), link('older', 'h'),
    link('hidden', 'me'), { ...link('sib', 'me'), status: 'uncertain' as const }]
  const graph = new Map(names.map(id => [id, relatives(id, links, ids)]))
  const all = layout('me', graph, ids)
  expect(all.nodes.map(n => n.id)).toEqual(names.slice(0, 9))
  expect(all.nodes.filter(n => n.depth === 4).map(n => n.id)).toEqual(['g', 'h'])
  expect(layout('me', graph, new Set(['me', 'a'])).nodes.map(n => n.id)).toEqual(['me', 'a', 'b', 'c'])
})

test('shared ancestors appear once with both edges and no inferred siblings or spouses', () => {
  const links = [link('a', 'me'), link('b', 'me', 'adoptive'), link('c', 'a'), link('c', 'b'),
    link('a', 'older'), link('me', 'sib', 'halfSibling'), link('me', 'kid'), link('me', 'a')]
  const graph = new Map(names.map(id => [id, relatives(id, links, ids)]))
  const tree = layout('me', graph, ids)
  expect(tree.nodes.map(n => n.id)).toEqual(['me', 'a', 'b', 'c'])
  expect(tree.edges).toHaveLength(4)
  expect(graph.get('me')?.peers.map(p => p.id)).toEqual(['sib'])
  expect(graph.get('me')?.children.map(p => p.id)).toEqual(['kid', 'a'])
})
