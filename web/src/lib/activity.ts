import { priorityNames, type Activity, type Priority } from './api'
import { t } from './i18n.svelte'
import { showDate } from './project.svelte'

export const person = (name: string) => name || t('Mantan anggota')

/** Satu perubahan dalam kalimat. prefix adalah kode proyek untuk menyebut tugas lain. */
export function describe({ actor, verb, old, new: now }: Activity, prefix: string): string {
  const who = person(actor)
  const code = (n: string) => `${prefix}-${n}`
  switch (verb) {
    case 'created':
      return t('{0} membuat tugas ini', who)
    case 'comment':
      return t('{0} berkomentar', who)
    case 'title':
      return t('{0} mengubah judul menjadi "{1}"', who, now)
    case 'description':
      return t('{0} mengubah deskripsi', who)
    case 'state':
      return t('{0} mengubah status dari {1} ke {2}', who, old, now)
    case 'priority':
      return t('{0} mengubah prioritas dari {1} ke {2}', who, t(priorityNames[old as Priority]), t(priorityNames[now as Priority]))
    case 'assignee':
      return now ? t('{0} menugaskan {1}', who, now) : t('{0} melepas {1} dari tugas ini', who, old)
    case 'label':
      return now ? t('{0} menambah label {1}', who, now) : t('{0} melepas label {1}', who, old)
    case 'start_date':
      return now ? t('{0} mengubah tanggal mulai menjadi {1}', who, showDate(now)) : t('{0} menghapus tanggal mulai', who)
    case 'due_date':
      return now ? t('{0} mengubah tenggat menjadi {1}', who, showDate(now)) : t('{0} menghapus tenggat', who)
    case 'estimate':
      return now ? t('{0} mengubah poin menjadi {1}', who, now) : t('{0} menghapus poin', who)
    case 'parent':
      return now ? t('{0} memilih {1} sebagai tugas induk', who, code(now)) : t('{0} melepas tugas induk {1}', who, code(old))
    case 'cycle':
      return now ? t('{0} memasukkan tugas ke {1}', who, now) : t('{0} mengeluarkan tugas dari {1}', who, old)
    case 'module':
      return now ? t('{0} memasukkan tugas ke modul {1}', who, now) : t('{0} mengeluarkan tugas dari modul {1}', who, old)
    case 'attachment':
      return now ? t('{0} melampirkan {1}', who, now) : t('{0} menghapus lampiran {1}', who, old)
  }
  return t('{0} mengubah tugas ini', who) // jenis baru dari server yang lebih baru
}
