<script lang="ts">
  import { NativeSelect } from '$lib/components/ui/native-select'
  import type { Issue } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import type { ProjectData } from '../lib/project.svelte'

  let { data, issue, field, disabled, ...rest }: { data: ProjectData; issue: Issue; field: 'cycle_id' | 'module_id'; disabled: boolean; variant?: 'ghost'; 'aria-label'?: string } = $props()
  const options = $derived(field === 'cycle_id' ? data.detail!.cycles : data.detail!.modules)
</script>

<NativeSelect {...rest} {disabled} value={issue[field] ?? ''} onValueChange={(v) => data.edit(issue.id, { [field]: v || null })}>
  <option value="">{field === 'cycle_id' ? t('Tanpa sprint') : t('Tanpa modul')}</option>
  {#each options as o (o.id)}<option value={o.id}>{o.name}</option>{/each}
</NativeSelect>
