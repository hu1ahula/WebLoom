import { randomUUID } from 'node:crypto'
import { z } from 'zod'
import { runCli } from '../src/cli.ts'
import { prepareTask } from '../src/task.ts'

// A template cannot carry a previous run's identity.
const template = z.looseObject({ metadata: z.strictObject({ taskId: z.string() }) })

export function createLocalRun(input: unknown) {
  const task = template.parse(input)
  return prepareTask({ ...task, metadata: {
    taskId: task.metadata.taskId, runId: randomUUID(), createdAt: new Date().toISOString()
  } })
}

if (import.meta.main) await runCli(createLocalRun)
