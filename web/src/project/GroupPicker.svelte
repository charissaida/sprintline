<script lang="ts">
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { groupings, type GroupBy } from '../lib/filter'
  import { t } from '../lib/i18n.svelte'
  let { by = $bindable() }: { by: GroupBy } = $props()
</script>

<label class="hint flex items-center gap-1 whitespace-nowrap">
  <span class="max-sm:sr-only">{t('Kelompokkan menurut')}</span>
  <NativeSelect variant="ghost" class="w-auto" bind:value={by} onchange={() => localStorage.setItem('group-by', by)}>
    {#each Object.entries(groupings) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
  </NativeSelect>
</label>
