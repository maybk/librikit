import type { MessageSchema } from '../zh-CN'
import { chrome, common, format } from './common'
import { diagnostics } from './diagnostics'
import { notices } from './errors'
import { nav } from './nav'
import { presets } from './presets'
import { settings } from './settings'
import { clean, rules, steps } from './steps'
import { tasks } from './tasks'
import { batch, merge, workbench } from './workbench'

const enUS: MessageSchema = {
  common,
  format,
  notices,
  nav,
  chrome,
  workbench,
  merge,
  batch,
  steps,
  clean,
  rules,
  diagnostics,
  presets,
  tasks,
  settings,
}

export default enUS
