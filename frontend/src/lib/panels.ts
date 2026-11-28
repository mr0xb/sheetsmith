// Dock panel registry. To add a panel, write a component and add an entry;
// `when` controls visibility (e.g. only when a sticker is selected).
import type { Component } from 'svelte'
import AdjustmentsPanel from '../components/panels/AdjustmentsPanel.svelte'
import LayersPanel from '../components/panels/LayersPanel.svelte'
import LayoutPanel from '../components/panels/LayoutPanel.svelte'
import PagePanel from '../components/panels/PagePanel.svelte'
import PlacementPanel from '../components/panels/PlacementPanel.svelte'
import TextPanel from '../components/panels/TextPanel.svelte'
import { app } from './state.svelte'

export interface PanelDef {
  id: string
  /** Tab the panel lives in. */
  tab: 'sticker' | 'sheet'
  component: Component
  when?: () => boolean
}

export const tabs = [
  { id: 'sticker', label: 'Sticker' },
  { id: 'sheet', label: 'Sheet' },
] as const

export const panels: PanelDef[] = [
  { id: 'text', tab: 'sticker', component: TextPanel, when: () => !!app.primary?.text },
  { id: 'placement', tab: 'sticker', component: PlacementPanel, when: () => !!app.primary },
  { id: 'adjustments', tab: 'sticker', component: AdjustmentsPanel, when: () => !!app.primary },
  { id: 'page', tab: 'sheet', component: PagePanel },
  { id: 'layout', tab: 'sheet', component: LayoutPanel },
]

/** Always shown below the tabs. */
export const bottomPanel: Component = LayersPanel
