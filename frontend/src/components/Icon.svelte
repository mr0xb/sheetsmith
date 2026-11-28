<!-- Central icon set (Lucide, ISC license). Use <Icon name="..."/> so icons
     can be swapped in one place. -->
<script lang="ts" module>
  import AlertTriangle from '@lucide/svelte/icons/triangle-exclamation-point'
  import Bug from '@lucide/svelte/icons/bug'
  import Check from '@lucide/svelte/icons/check'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import CircleX from '@lucide/svelte/icons/circle-x'
  import Copy from '@lucide/svelte/icons/copy'
  import CopyPlus from '@lucide/svelte/icons/copy-plus'
  import Download from '@lucide/svelte/icons/download'
  import Eraser from '@lucide/svelte/icons/eraser'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Eye from '@lucide/svelte/icons/eye'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import FlipH from '@lucide/svelte/icons/square-axis-dashed-vertical'
  import FlipV from '@lucide/svelte/icons/square-axis-dashed-horizontal'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Hand from '@lucide/svelte/icons/hand'
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import Info from '@lucide/svelte/icons/info'
  import Layers from '@lucide/svelte/icons/layers'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import Loader from '@lucide/svelte/icons/loader-circle'
  import Minus from '@lucide/svelte/icons/minus'
  import Monitor from '@lucide/svelte/icons/monitor'
  import Moon from '@lucide/svelte/icons/moon'
  import Pointer from '@lucide/svelte/icons/mouse-pointer-2'
  import Plus from '@lucide/svelte/icons/plus'
  import Printer from '@lucide/svelte/icons/printer'
  import Portrait from '@lucide/svelte/icons/rectangle-vertical'
  import Landscape from '@lucide/svelte/icons/rectangle-horizontal'
  import Redo from '@lucide/svelte/icons/redo-2'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import Save from '@lucide/svelte/icons/save'
  import Scan from '@lucide/svelte/icons/scan'
  import Search from '@lucide/svelte/icons/search'
  import Settings from '@lucide/svelte/icons/settings'
  import Sliders from '@lucide/svelte/icons/sliders-horizontal'
  import Square from '@lucide/svelte/icons/square'
  import Sticker from '@lucide/svelte/icons/sticker'
  import Sun from '@lucide/svelte/icons/sun'
  import Trash from '@lucide/svelte/icons/trash'
  import Type from '@lucide/svelte/icons/type'
  import Sheet from '@lucide/svelte/icons/file-spreadsheet'
  import Refresh from '@lucide/svelte/icons/refresh-cw'
  import Undo from '@lucide/svelte/icons/undo-2'
  import X from '@lucide/svelte/icons/x'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'

  const icons = {
    alert: AlertTriangle, bug: Bug, check: Check, eraser: Eraser, search: Search, 'chevron-down': ChevronDown, 'chevron-right': ChevronRight,
    'chevron-up': ChevronUp, 'circle-check': CircleCheck, 'circle-x': CircleX, copy: Copy, 'copy-plus': CopyPlus,
    download: Download, external: ExternalLink, eye: Eye, 'eye-off': EyeOff, 'flip-h': FlipH, 'flip-v': FlipV, open: FolderOpen,
    hand: Hand, import: ImagePlus, info: Info, layers: Layers, grid: LayoutGrid, loader: Loader, minus: Minus,
    monitor: Monitor, moon: Moon, pointer: Pointer, plus: Plus, printer: Printer, portrait: Portrait,
    landscape: Landscape, redo: Redo, 'rotate-ccw': RotateCcw, 'rotate-cw': RotateCw, save: Save, fit: Scan, settings: Settings,
    sliders: Sliders, square: Square, sticker: Sticker, sun: Sun, trash: Trash, type: Type, spreadsheet: Sheet, refresh: Refresh, undo: Undo, x: X,
    'zoom-in': ZoomIn, 'zoom-out': ZoomOut,
  }
  export type IconName = keyof typeof icons
</script>

<script lang="ts">
  let { name, size = 16, stroke = 1.75, class: cls = '' }: { name: IconName; size?: number; stroke?: number; class?: string } = $props()
  const C = $derived(icons[name])
</script>

<C {size} strokeWidth={stroke} class={cls} />
