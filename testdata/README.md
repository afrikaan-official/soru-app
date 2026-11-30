# testdata

Duman testi ve eval seti icin soru fotograflari. Icerik repoya girmez.

## Format

JPEG, PNG, WebP veya GIF. **HEIC CALISMAZ** - Anthropic API'si kabul etmiyor.

iPhone foto kutuphanesinden gelen HEIC'i cevirmek icin (macOS, ek kurulum
gerekmez):

    sips -s format jpeg soru.heic --out soru.jpg

## Kullanim

    cd api
    SMOKE_QUESTION_IMAGE=../testdata/soru.jpg \
      go test -tags smoke ./internal/ai/ -run TestLiveSolve -v
