// The Settings window's tree. To add a page, write a component in
// components/settings/ and add a leaf here; groups only hold other nodes
// (selecting one shows its children as links). Keywords make a page show up
// in the tree search for words that aren't in its title.
import type { Component } from 'svelte'
import AppearancePage from '../components/settings/AppearancePage.svelte'
import McpPage from '../components/settings/McpPage.svelte'
import PanelsPage from '../components/settings/PanelsPage.svelte'
import UnitsPage from '../components/settings/UnitsPage.svelte'

export interface SettingsNode {
  id: string
  label: string
  /** One line, shown on the parent group's page. */
  description?: string
  keywords?: string[]
  component?: Component
  children?: SettingsNode[]
}

export const SETTINGS_TREE: SettingsNode[] = [
  {
    id: 'appearance-behavior',
    label: 'Appearance & Behavior',
    children: [
      {
        id: 'appearance',
        label: 'Appearance',
        description: 'Color theme, including your own themes from JSON files.',
        keywords: ['theme', 'dark', 'light', 'colors', 'system', 'nord', 'dracula', 'json', 'reload'],
        component: AppearancePage,
      },
      {
        id: 'panels',
        label: 'Panels',
        description: "Reset the side panel's size and collapsed sections.",
        keywords: ['dock', 'layout', 'reset', 'width', 'stickers list', 'collapsed'],
        component: PanelsPage,
      },
    ],
  },
  {
    id: 'editor',
    label: 'Editor',
    children: [
      {
        id: 'units',
        label: 'Units',
        description: 'Inches, millimeters, centimeters or points.',
        keywords: ['inches', 'millimeters', 'mm', 'cm', 'points', 'measurement'],
        component: UnitsPage,
      },
    ],
  },
  {
    id: 'tools',
    label: 'Tools',
    children: [
      {
        id: 'mcp',
        label: 'MCP Server',
        description: 'Let AI assistants on this computer or your network work on the open sheet.',
        keywords: ['ai', 'claude', 'assistant', 'model context protocol', 'token', 'port', 'server', 'network', 'listen', 'address', 'host', 'lan', 'remote'],
        component: McpPage,
      },
    ],
  },
]

/** A node with its ancestors (outermost first). */
export interface Located {
  node: SettingsNode
  path: SettingsNode[]
  depth: number
}

export function locate(id: string, nodes = SETTINGS_TREE, path: SettingsNode[] = []): Located | null {
  for (const n of nodes) {
    if (n.id === id) return { node: n, path, depth: path.length }
    if (n.children) {
      const found = locate(id, n.children, [...path, n])
      if (found) return found
    }
  }
  return null
}

function matches(n: SettingsNode, q: string): boolean {
  return [n.label, n.description ?? '', ...(n.keywords ?? [])].some((s) => s.toLowerCase().includes(q))
}

/**
 * The ids a search keeps: matching nodes, their ancestors, and every node
 * under a matching group. null when there is no query (everything shows).
 */
export function searchTree(query: string): Set<string> | null {
  const q = query.trim().toLowerCase()
  if (!q) return null
  const keep = new Set<string>()
  const addAll = (n: SettingsNode) => {
    keep.add(n.id)
    n.children?.forEach(addAll)
  }
  const walk = (n: SettingsNode, path: SettingsNode[]) => {
    if (matches(n, q)) {
      addAll(n)
      path.forEach((p) => keep.add(p.id))
    }
    n.children?.forEach((c) => walk(c, [...path, n]))
  }
  SETTINGS_TREE.forEach((n) => walk(n, []))
  return keep
}

/** The rows the tree shows, in order, given the filter and collapsed groups. */
export function visibleRows(keep: Set<string> | null, collapsed: Set<string>): Located[] {
  const rows: Located[] = []
  const walk = (nodes: SettingsNode[], path: SettingsNode[]) => {
    for (const n of nodes) {
      if (keep && !keep.has(n.id)) continue
      rows.push({ node: n, path, depth: path.length })
      // A search shows every match, even inside collapsed groups.
      if (n.children && (keep || !collapsed.has(n.id))) walk(n.children, [...path, n])
    }
  }
  walk(SETTINGS_TREE, [])
  return rows
}

/** Splits text around the first case-insensitive match of query, for highlighting. */
export function splitMatch(text: string, query: string): [string, string, string] {
  const q = query.trim().toLowerCase()
  const i = q ? text.toLowerCase().indexOf(q) : -1
  return i < 0 ? [text, '', ''] : [text.slice(0, i), text.slice(i, i + q.length), text.slice(i + q.length)]
}
