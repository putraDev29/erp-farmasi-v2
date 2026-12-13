// Kecilkan foto di browser sebelum diunggah (sama dengan batas di server: sisi terpanjang 1600 px,
// JPG kualitas 0.75). PDF/dokumen lain, GIF, dan WEBP dikirim apa adanya. Hasil hanya dipakai bila lebih kecil.
const MAX_SIDE = 1600;
const JPEG_QUALITY = 0.75;

export async function compressImageFile(file: File): Promise<File> {
  const type = file.type.toLowerCase();
  const isJpeg = type === "image/jpeg" || type === "image/jpg";
  const isPng = type === "image/png";
  if ((!isJpeg && !isPng) || typeof createImageBitmap !== "function") return file;
  try {
    // imageOrientation: foto HP yang miring diputar sesuai tag EXIF-nya
    const bmp = await createImageBitmap(file, { imageOrientation: "from-image" } as ImageBitmapOptions);
    const scale = Math.min(1, MAX_SIDE / Math.max(bmp.width, bmp.height));
    // PNG kecil (logo/ikon) tidak perlu digambar ulang: hasil PNG dari canvas sering malah lebih besar
    if (isPng && scale === 1) {
      bmp.close();
      return file;
    }
    const w = Math.max(1, Math.round(bmp.width * scale));
    const h = Math.max(1, Math.round(bmp.height * scale));
    const canvas = document.createElement("canvas");
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      bmp.close();
      return file;
    }
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(bmp, 0, 0, w, h);
    bmp.close();
    const blob = await new Promise<Blob | null>((res) =>
      canvas.toBlob(res, isJpeg ? "image/jpeg" : "image/png", isJpeg ? JPEG_QUALITY : undefined)
    );
    if (!blob || blob.size >= file.size) return file;
    return new File([blob], file.name, { type: blob.type, lastModified: file.lastModified });
  } catch {
    return file;
  }
}

/** Ganti semua foto di FormData dengan versi yang sudah dikecilkan (urutan & nama field tetap). */
export async function compressFormDataImages(fd: FormData): Promise<FormData> {
  const entries = Array.from(fd.entries());
  if (!entries.some(([, v]) => v instanceof File && /^image\/(jpe?g|png)$/i.test(v.type))) return fd;
  const out = new FormData();
  for (const [k, v] of entries) {
    if (v instanceof File) {
      const f = await compressImageFile(v);
      out.append(k, f, f.name);
    } else {
      out.append(k, v);
    }
  }
  return out;
}
