package api

import (
	"net/http"
	"strings"
)

// english membaca bahasa yang dipilih di aplikasi. Tanpa header, bahasanya Indonesia.
func english(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "en")
}

func translate(r *http.Request, message string) string {
	if en, ok := messagesEN[message]; ok && english(r) {
		return en
	}
	return message
}

const stateUsed = "Status masih dipakai %d tugas. Pindahkan tugasnya dulu."

var messagesEN = map[string]string{
	stateUsed: "Tasks still using this status: %d. Move them first.",

	"Terlalu banyak percobaan. Coba lagi beberapa menit lagi.": "Too many attempts. Try again in a few minutes.",
	"Silakan masuk.":                                                                   "Please sign in.",
	"Sesi berakhir. Silakan masuk lagi.":                                               "Your session has ended. Please sign in again.",
	"Data ini sudah berubah sejak Anda membukanya.":                                    "This has changed since you opened it.",
	"Data tidak ditemukan.":                                                            "Not found.",
	"Anda tidak memiliki izin untuk tindakan ini.":                                     "You do not have permission to do this.",
	"Permintaan bentrok dengan data yang sudah ada. Muat ulang halaman.":               "The request conflicts with existing data. Reload the page.",
	"Ruang kerja harus memiliki minimal satu admin.":                                   "A workspace must have at least one admin.",
	"Tautan sudah tidak berlaku.":                                                      "This link is no longer valid.",
	"Server sedang sibuk. Coba lagi.":                                                  "The server is busy. Try again.",
	"Terjadi kesalahan di server.":                                                     "Something went wrong on the server.",
	"Permintaan harus berupa JSON.":                                                    "The request must be JSON.",
	"Permintaan terlalu besar.":                                                        "The request is too large.",
	"Format permintaan tidak valid.":                                                   "The request format is not valid.",
	"Teks mengandung karakter yang tidak diizinkan.":                                   "The text contains characters that are not allowed.",
	"Nama harus 1-80 karakter.":                                                        "The name must be 1-80 characters.",
	"Nama mengandung karakter yang tidak diizinkan.":                                   "The name contains characters that are not allowed.",
	"Alamat email tidak valid.":                                                        "The email address is not valid.",
	"Permintaan tidak dikenal.":                                                        "Unknown request.",
	"Password minimal 10 karakter.":                                                    "The password must be at least 10 characters.",
	"Email atau password salah.":                                                       "Wrong email or password.",
	"Permintaan tidak valid.":                                                          "The request is not valid.",
	"Kode harus 1-10 huruf besar atau angka, dan diawali huruf.":                       "The code must be 1-10 capital letters or numbers, starting with a letter.",
	"Visibilitas tidak dikenal.":                                                       "Unknown visibility.",
	"Deskripsi proyek maksimal 500 karakter.":                                          "The project description can be at most 500 characters.",
	"Role tidak dikenal.":                                                              "Unknown role.",
	"Warna atau kelompok status tidak valid.":                                          "The status color or group is not valid.",
	"Warna tidak valid.":                                                               "The color is not valid.",
	"Kolom wajib tidak boleh kosong.":                                                  "Required fields cannot be empty.",
	"Judul harus 1-250 karakter.":                                                      "The title must be 1-250 characters.",
	"Deskripsi terlalu panjang.":                                                       "The description is too long.",
	"Komentar terlalu panjang.":                                                        "The comment is too long.",
	"Komentar tidak boleh kosong.":                                                     "The comment cannot be empty.",
	"Berkas tidak diterima dengan lengkap. Coba lagi.":                                 "The file did not arrive completely. Try again.",
	"Ukuran berkas maksimal 10 MB.":                                                    "Files can be at most 10 MB.",
	"Satu tugas maksimal memiliki 500 komentar.":                                       "A task can have at most 500 comments.",
	"Satu tugas maksimal memiliki 50 lampiran.":                                        "A task can have at most 50 attachments.",
	"Lampiran di ruang kerja ini sudah mencapai batas 1 GB. Hapus yang tidak dipakai.": "Attachments in this workspace have reached the 1 GB limit. Delete some you no longer need.",
	"Lampiran yang Anda unggah sudah mencapai batas 5 GB. Hapus yang tidak dipakai.":   "Your uploaded attachments have reached the 5 GB limit. Delete some you no longer need.",
	"Browser ini tidak mendukung notifikasi push.":                                     "This browser does not support push notifications.",
	"Satu proyek maksimal memiliki 500 halaman.":                                       "A project can have at most 500 pages.",
	"Halaman ini terkunci. Buka kuncinya sebelum mengubah.":                            "This page is locked. Unlock it before editing.",
	"Halaman terlalu panjang. Bagi menjadi beberapa halaman.":                          "The page is too long. Split it into several pages.",
	"Tampilan atau saringan tidak valid.":                                              "The view or filter is not valid.",
	"Anda sudah menyimpan 50 tampilan di proyek ini. Hapus yang tidak dipakai.":        "You have already saved 50 views in this project. Delete the ones you do not use.",
	"Prioritas tidak dikenal.":                                                         "Unknown priority.",
	"Estimasi harus 0-999.":                                                            "Points must be 0-999.",
	"Tanggal tidak valid.":                                                             "The date is not valid.",
	"Tanggal mulai tidak boleh melewati tenggat.":                                      "The start date cannot be after the due date.",
	"Judul wajib diisi.":                                                               "A title is required.",
	"ID tidak valid.":                                                                  "The ID is not valid.",
	"Satu kiriman impor berisi 1-100 tugas.":                                           "One import request holds 1-100 tasks.",
	"Format ekspor tidak dikenal.":                                                     "Unknown export format.",
	"Maksimal 20 pilihan.":                                                             "At most 20 choices.",
	"Alamat harus 3-40 karakter: huruf kecil, angka, atau tanda hubung.":               "The address must be 3-40 characters: lowercase letters, numbers, or hyphens.",
	"Jumlah pemakaian tautan harus 1-500.":                                             "The link limit must be 1-500 people.",
	"Admin hanya dapat diundang lewat email.":                                          "Admins can only be invited by email.",
	"Data yang dipilih sudah tidak ada. Muat ulang halaman.":                           "The selected item no longer exists. Reload the page.",
	"Penanggung jawab harus memiliki akses ke proyek.":                                 "The assignee must have access to the project.",
	"Tugas induk tidak boleh berada di bawah tugas ini.":                               "The parent task cannot be below this task.",
	"Tugas induk tidak ditemukan di proyek ini.":                                       "The parent task was not found in this project.",
	"Ruang kerja sudah mencapai batas 500 proyek.":                                     "The workspace has reached the limit of 500 projects.",
	"Kode itu sudah dipakai proyek lain.":                                              "Another project already uses that code.",
	"Tamu ruang kerja tidak dapat menjadi admin proyek.":                               "A workspace guest cannot be a project admin.",
	"Satu proyek maksimal memiliki 30 status.":                                         "A project can have at most 30 statuses.",
	"Proyek harus memiliki minimal satu status.":                                       "A project must have at least one status.",
	"Satu proyek maksimal memiliki 200 label.":                                         "A project can have at most 200 labels.",
	"Tanggal selesai tidak boleh sebelum tanggal mulai.":                               "The end date cannot be before the start date.",
	"Sprint maksimal berlangsung 1 tahun.":                                             "A sprint can last at most 1 year.",
	"Satu proyek maksimal memiliki 200 sprint.":                                        "A project can have at most 200 sprints.",
	"Satu proyek maksimal memiliki 200 modul.":                                         "A project can have at most 200 modules.",
	"Penanggung jawab dan anggota modul harus memiliki akses ke proyek.":               "The lead and members of a module must have access to the project.",
	"Label dengan nama itu sudah ada.":                                                 "A label with that name already exists.",
	"Alamat itu sudah dipakai.":                                                        "That address is already taken.",
}
