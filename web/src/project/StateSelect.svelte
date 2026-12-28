<script lang="ts">
  import { NativeSelect } from '$lib/components/ui/native-select'
  import type { Issue } from '../lib/api'
  import type { ProjectData } from '../lib/project.svelte'
  import StateBar from './StateBar.svelte'
  let { data, issue, disabled }: { data: ProjectData; issue: Issue; disabled: boolean } = $props()
  const current = $derived(data.detail?.states.find((s) => s.id === issue.state_id))
</script>

<span class="flex min-w-0 items-center">
  <StateBar state={current} />
  <NativeSelect variant="ghost" aria-label={`Status ${issue.title}`} {disabled} value={issue.state_id} onValueChange={(state_id) => data.edit(issue.id, { state_id })}>
    {#each data.detail?.states ?? [] as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
  </NativeSelect>
</span>
