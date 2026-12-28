<script lang="ts">
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { lang, langNames, setLang, t, type Lang } from './i18n.svelte'
  const id = $props.id()
</script>

<div class="flex items-center justify-between gap-4">
  <div>
    <label class="font-medium" for={id}>{t('Bahasa')}</label>
    <p class="hint" id={id + 'h'}>{t('Hanya untuk Anda, di perangkat ini.')}</p>
  </div>
  <NativeSelect {id} aria-describedby={id + 'h'} class="w-36 shrink-0" value={lang.value} onValueChange={(v) => setLang(v as Lang)}>
    {#each Object.entries(langNames) as [value, name] (value)}<option {value} lang={value}>{name}</option>{/each}
  </NativeSelect>
</div>
