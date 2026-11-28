// Maps a Spec kind (from Go's params package) to the component that edits it.
// To add a new control kind: add the Kind in internal/params/params.go and
// types.ts, write a component with the ControlProps props, and add it here.
import type { Component } from 'svelte'
import type { Kind, Spec } from '../types'
import ColorControl from './ColorControl.svelte'
import CurveControl from './CurveControl.svelte'
import FileControl from './FileControl.svelte'
import LengthControl from './LengthControl.svelte'
import NumberControl from './NumberControl.svelte'
import SelectControl from './SelectControl.svelte'
import SliderControl from './SliderControl.svelte'
import ToggleControl from './ToggleControl.svelte'

export interface ControlProps {
  spec: Spec
  value: unknown
  /** continuous = true while dragging; such edits merge into one undo step. */
  onchange: (value: unknown, continuous: boolean) => void
}

export const controls: Record<Kind, Component<ControlProps>> = {
  slider: SliderControl,
  number: NumberControl,
  length: LengthControl,
  toggle: ToggleControl,
  select: SelectControl,
  color: ColorControl,
  curve: CurveControl,
  file: FileControl,
}
