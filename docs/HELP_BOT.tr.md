# Makro

Bu sayfa yalnızca bot kütüphanesi (oBot'un isteğe bağlı ayrı dosyası) oyunla aynı klasörde bulunduğunda
listelenir. Makro o zaman karakterini oyunun içinde senin yerine oynar: **profilindeki** ayarlara göre avlanır, item toplar, iksir içer, buffları aktif tutar ve diğer işlemleri gerçekleştirir. Hiçbir zaman kendiliğinden açılmaz.

## Açmak

- Ekrandaki saat simgesi, item sandığı simgesinin yanında, Makro penceresini açar ve kapatır.
  Fare üzerindeyken aydınlanır, basılıyken koyulaşır ve makro açıkken parlar.
- Eylem penceresindeki **Makro** girişi de aynısını yapar.
- Escape -> Sistem -> **Makro**.

Pencerenin başlığı sunucunun adı ve ardından "Macro"dur, örneğin "OpenSRO Macro". Pencereyi
kapatmak makroyu durdurmaz.

## Makro penceresi

- **Başlat / Durdur** makroyu açar ve kapatır. Oyun önce sunucuya sorar; botlara izin vermeyen
  sunucu isteği reddeder ve pencerede bir uyarı gösterilir. Makro açıkken ekranda "Bot açık" yazısı durur ve
  elle oynamayı sürdürebilirsin.
- **Makro** sayfası: orijinal makrodaki gibi dört satır: **Oto. İksir**, **Oto. Beceriler**,
  **Oto. Av** ve **Oto. Parti**. Her birinde ilgili özelliği açıp kapatabileceğin bir anahtar (etiketi açık mı kapalı mı
  olduğunu söyler) ve bir **Seçenekler** düğmesi vardır. Anahtarın değişikliği profile hemen kaydedilir ve
  bir sonraki **Başlat** ile kullanılır.
- **Durum** sayfası: durum, profil dosyasının yeri, makronun ne yapacağı
  (davranışlar), oturum istatistikleri ve en yeni kaydın en altta gösterildiği günlük. Rakamlar
  makronun çalıştığı süre, öldürülenler, kazanılan deneyim ve altın, toplananlar,
  kullanılan itemler ve ölümlerdir; ilk dakikadan sonra saatlik ortalamalar da gösterilir, örneğin
  `(450/h)`. **Durdur** dedikten sonra bir sonraki **Başlat**'a kadar kalırlar.
- Makro karakterinin beceri bilgilerini aldığında bunları günlükte listeler: her birinin
  İngilizce adı, bilinen en yüksek seviyesi ve id'si.
- **Profil** sayfası: elle yazmak için profilin metni (aşağıda).

## Makro sayfası

- **Seçenekler**, Makro penceresinin yerine ayar penceresini o satırın sekmesinde açar. Sekmeleri
  **Oto. İksir**, **Oto. Beceriler**, **Oto. Av**, **Oto. Topla**, **Kasabaya dön**
  ve **Oto. Parti**'dir. **Kaydet** bütün sekmeleri profile yazar, **İptal** değişiklikleri kaydetmeden kapatır;
  ikisinde de Makro penceresi geri gelir. Yanlış bir değer, örneğin sayı yerine bir sözcük,
  sekmesinde belirtilir ve hiçbir şey kaydedilmez.
- Bir satırı kapatmak ayarlarını pencerede tutar: yeniden açınca geri gelirler.
  Satır kapalıyken kaydedilen ayarlar da böyle tutulur ve satır açılınca kullanılır.
- **Oto. Beceriler**, Oto. Av'ın kullandığı saldırı becerilerini ve buff becerilerini içerir.
  **Oto. Parti** parti ayarlarını içerir. Hiçbir şey seçilmemişken birini açmak sekmesini
  açar: seçimini yapıp **Kaydet** düğmesine bastığında özellik etkinleşir.
- Sayfa profil dosyasının tamamını yeniden yazar. Dosyadaki bir yorum (`#` satırı) korunmaz
  ve sayfa bir yorum sildiğinde bunu söyler.
- **Profil** sayfasında kaydedilmemiş metin varken Makro sayfası hiçbir şeyi değiştirmez: önce o metni
  kaydet ya da geri al.
- Henüz kayıtlı bir profil yoksa sayfa örnek profilin ayarlarını gösterir ve ilk değişiklik onları
  profil olarak kaydeder.

**Oto. İksir** sekmesi: bir yüzdenin altında HP ve MP iksirleri; HP'nin ya da MP'nin bir yüzdesinin
altında vigor iksirleri; iyileştirdikleri durumlar için Universal Pill ve Purification Pill; bir pet için
yüzdenin altında HP iksirleri, açlık yüzdesinin altında yiyecek ve diriltme; ve
**Çağırma Tetikleyici**: çağrılacak petler (itemlerinin id'leri) ve saldırıp saldırmayacakları, toplayıp toplamayacakları.
Makro Oto. İksir açıkken çalıştığında oyunun kendi Otomatik ilaç özelliği (Seçenek penceresinde) devre dışı kalır. Böylece iki özellik aynı anda iksir kullanmaz. Oto. İksir kapalıyken ya da makro durmuşken
oyunun Otomatik ilacı ayarlandığı gibi çalışır.

**Oto. Beceriler** sekmesi: solda karakterin edindiği beceriler; **Ekle >**, **< Çıkar**,
**Yukarı** ve **Aşağı** sağdaki saldırı listesini ve buff listesini doldurur. Saldırı listesindeki ilk beceriye öncelik verilir. Bu becerinin bekleme süresi dolana kadar sıradaki hazır beceri kullanılır. Edinilen beceriler listesi, oyun karakterin becerilerini alınca dolar.
Bir imbue **(imbue)** ile işaretlidir ve iki listede de durabilir: savaşta vuruşlardan önce kullanılır ve
bitince yenilenir, aynı anda yalnızca bir imbue aktif olabilir. **(öğrenilmedi)** işaretli beceri başka bir karakterindir.

**Oto. Av** sekmesi: avlanacak canavarlar (bir ad, virgülle ayrılmış birkaç ad ya da hepsi için `any`), önce
avlanacaklar, adına veya rütbesine göre saldırılmayacak canavarlar, **Savaşılan canavarlara
saldırma** ve çıldırma modu. **Savaşılan canavarlara saldırma** başta işaretlidir: makro, başka bir oyuncuya
vuran ya da son 10 saniyede başka bir oyuncunun beceri kullandığı canavarı rahat
bırakır. Ancak makro, karakterine saldıran veya ilk olarak karakterinin vurduğu canavarlarla savaşmaya devam eder. Partin ve kendi petlerin başka oyuncu sayılmaz. **Avlanma
Menzilini Yapılandır**: **Tümü** ya da mini haritada gösterilen X ve Y koordinatlarının çevresinde 30-100 m yarıçaplı bir alan. **Burası**
mini haritanın şu an gösterdiği X ve Y'yi yazar; zindanda mini harita bunları göstermez, elle yaz.
**Oto. Geri Dönmeyi Yapılandır**: belirlenen süre (saat) dolunca kasabaya dönüş. **Oto. Diriltmeyi Yapılandır**: bir
Resurrection Scroll, karakterin düştüğü yerde dirilme ve bir bekleme.

**Oto. Topla** sekmesi: yerde bırakılacaklar, mühürlü itemler ve yalnızca petin toplayıp toplamayacağı.
**Kasabaya dön** sekmesi: NPC, onarım, satılacaklar ve stokta tutulacaklar. **Oto. Parti**
sekmesi: kimin davetlerinin kabul edileceği, arkadaşlar, kimin davet edileceği ve parti ayarları.

Başlığında kutu olan bir grup (Oto. Topla, Kasabaya dön, Çağırma Tetikleyici, Oto.
Diriltmeyi Yapılandır) kutu işaretliyken kullanılır; kutu işaretli değilse o grubun ayarları profile eklenmez.

Her ayar, aşağıdaki profil anahtarlarından biridir.

## Profili elle yazmak

Profil, bölümlerden oluşan bir metindir. **Profil** sayfasında durur:

- Her karakterin kendi profili vardır. Profili olmayan karakter örnekle başlar ve önceki sürümlerde tüm karakterlerin kullandığı ortak profili kopyalamak isteyip istemediğin sana bir kez sorulur.
- **Kaydet** onu yazar (oyunun kullanıcı klasöründeki `bot` klasöründe, adını hesaptan ve
  karakterden alan bir dosya) ve makronun onunla
  başlayıp başlamayacağını söyler. Her durumda kaydedilir, yani yarıda bırakabilirsin; profilde hata varsa makro başlamaz ve aynı hata mesajı gösterilir.
- **Kontrol** aynısını kaydetmeden söyler.
- **Örnek** alana başlangıç için bir profil koyar: normal saldırıyla her şeyi avlar,
  toplar ve iksir içer. Alanda başka metin varsa önce sorar.
- **Geri al** kayıtlı profili yeniden okur. Değişiklikler kaybolacaksa önce sorar.
- Sağ üstteki **Kaydedilmedi**, alanın kayıtlı olandan farklı olduğu anlamına gelir. Metin, sayfadan
  ayrılsan ya da pencereyi kapatsan da oyun kapanana kadar alanda kalır.
- Kayıtlı bir profil bir sonraki **Başlat** ile kullanılır. Açık olan makro, başladığı
  profili korur.
- Henüz kayıtlı profil yokken alan örnekle başlar: **Kaydet**, sonra **Başlat**.
- Alana yazarken oyunun tuşları bir şey yapmaz (F1-F12 ve Print Screen dışında). Escape
  ya da dünyaya bir tıklama tuşları oyuna geri verir. Kopyala, kes, yapıştır, geri al ve tümünü
  seç: Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z ve Ctrl+A.

## Bir profil nasıl okunur

- Bir bölüm köşeli parantez içindeki adıyla başlar, örneğin `[hunt]`, ve anahtarları her satıra
  bir tane olmak üzere altında gelir: `key = value`.
- Yazılmayan bölüm kapalıdır. `#` ile başlayan satır yorumdur: bir satırı kapatmak için önüne `#`
  koy, açmak için kaldır.
- Metin değerleri çift tırnak içinde, listeler köşeli parantez içindedir.
- Anahtarlar ve sabit sözcükler İngilizcedir. Canavar ve beceri adlarını oyunun gösterdiği gibi
  Türkçe ya da İngilizce yazabilirsin.

Küçük bir profil:

```
[hunt]
monsters = "any"

[loot]
gold_only = false

[potions]
health_below = 60
mana_below = 30
```

## Bölümler ve anahtarları

**[hunt]** -- canavarlarla savaşmak (Oto. Av).

- `monsters`: bir canavarın adı, virgülle ayrılmış birkaç ad (`"Mangyang, Wolf"`) ya da hepsi için `"any"`
  (varsayılan). Karaktere vuran canavarla adı ne olursa olsun savaşılır.
- `skip = ["Wolf"]`: rahat bırakılacak canavarların adları.
- `skip_ranks = ["giant", "unique"]`: rahat bırakılacak canavar rütbeleri: `"champion"`, `"unique"`,
  `"giant"`, `"titan"`, `"elite"`.
- `prefer = ["Mangyang"]`: ötekilerden önce savaşılacak canavarların adları.
- `area = { x = 6452.0, y = 786.0, radius = 50.0 }`: yalnızca bu dairenin içinde savaş ve
  boşalınca ortasına dön. `x` ve `y` mini haritanın gösterdiği X ve Y'dir; yarıçap da
  aynı birimdedir. (`x` ve `y` yerine `x` ve `z`, ortayı haritanın kendi biriminde verir;
  oBot'un belgelerindeki gibi, mini haritadaki bir birim, haritanın kendi ölçü biriminde on birime karşılık gelir.)
- `skills = [{ name = "Strike Smash" }, { id = 41, reuse_seconds = 4.0 }]`: canavara karşı kullanılacak
  beceriler, yeğlenen önce, adıyla ya da id'siyle (günlük
  karakterininkileri sıralar). Beceriyi adıyla belirtirsen karakterinin öğrendiği en yüksek seviye kullanılır.
  `reuse_seconds`, oyun dosyalarında belirtilen bekleme süresinin yerine geçer. Hiçbiri yoksa normal saldırı.
- `berserk = true`: gösterge savaşta her dolduğunda çıldırma moduna geç.
- `return_after_minutes = 60`: bu kadar dakika sonra bir Return Scroll oku ve artık avlanma.
  İksirler, bufflar ve petler sürer.

**[loot]** -- düşenleri toplamak (Seçenekler, Oto. Topla).

- `gold_only = true`: altını topla, bütün itemleri bırak.
- `skip = [4]`: yerde bırakılacak itemlerin id'leri.
- `leave = ["potions", "other"]`: yerde bırakılacak item türleri: `"equipment"` (ekipman), `"potions"` (iksirler),
  `"return_scrolls"`, `"other"` (diğerleri). Altın her zaman toplanır.
- `degree_at_least = 8`: bu derecenin altındaki ekipmanı bırak.
- `seals = true` (varsayılan): `leave` ve `degree_at_least` ne derse desin mühürlü bir item
  toplanır.
- `by = "pet"`: toplayıcı pet dışarıdayken yalnızca o toplar (**[pets]** altında `fetch = true`
  ile); karakter yalnızca o yokken toplar. Varsayılan `"both"` ile ikisi de
  toplar.

**[potions]** -- içmek ve iyileşmek (Oto. İksir).

- `health_below = 60`, `mana_below = 30`: bu yüzdenin altında bir HP ya da MP iksiri.
- `vigor_health_below = 40`, `vigor_mana_below = 20`: HP'nin ya da MP'nin bu yüzdesinin altında
  ikisini de dolduran bir vigor iksiri.
- `universal_pill = true`: donma, buz yanığı, elektrik çarpması, yanma, zehirlenme
  ya da zombi durumunda bir Universal Pill.
- `purification_pill = true`: bitirdiği öteki durumlara karşı bir Purification Pill, örneğin
  uyku, köklenme, yavaşlık, korku ve kanama (sersemleme değil). Bir hap kullandıktan sonra yenisini kullanmak için 20 saniye bekler.
- `pet_health_below = 50`: savaşan bir pet, binek ya da nakliye hayvanı için, HP'si bu yüzdenin
  altındayken bir pet HP iksiri.
- `pet_hunger_below = 30`: açlık göstergesi bu yüzdenin altındayken büyüme petini besle.
- `pet_revival = true`: ölen bir peti diriltme iksiriyle geri getir.

**[buffs]** -- karakterin bufflarını açık tutmak (Oto. Beceriler).

- `skills = ["Castle Shield", 113]`: buffı açık tutulacak beceriler, **[hunt]** bölümündeki gibi adla ya da
  id ile.

**[town]** -- malzeme azalınca ya da envanter dolunca kasabaya gitmek (Seçenekler, Kasabaya dön).

- `stock = [{ item = 4, at_least = 5, up_to = 50 }]`: id'siyle stokta tutulacak itemler. Sayı
  `at_least` altına inince karakter bir Return Scroll okur ve kasabada `up_to` sayısına kadar alır. Return
  Scroll'un kendisini de stokta tut, yoksa sonraki yolculuk için kalmaz.
- `npc = "NPC_CH_POTION"`: alışverişten önce yürünecek NPC, türünün anahtarıyla. Varıştan kısa süre
  sonra görünmezse karakter durduğu yerde alışveriş yapar.
- `sell = [900, 901]`: her ziyarette satılacak itemlerin id'leri.
- `repair = true`: her ziyarette her şeyi onart.
- `max_stacks = 40`: envanterde bu kadar yığın olunca da kasabaya git.
- Kasabadaki işleri bitince karakterin `area` ile belirlenen avlanma alanına yürüyerek döner.

**[revive]** -- ölen karakter dönüş noktasında dirilmek ister (Oto. Av).

- `at_present_point = true`: bunun yerine yattığı yerde.
- `scroll = true`: envanterde varsa önce, her ölümde bir kez, bir Resurrection Scroll oku.
- `wait_seconds = 30`: başka bir oyuncunun diriltebilmesi için önce bu kadar saniye yat.

**[party]** -- partiler (Seçenekler, Oto. Parti).

- `accept`: kimin davetleri kabul edilir: `"nobody"` (hiç kimsenin, varsayılan), `"friends"` (arkadaşların) ya da
  `"everybody"` (herkesin). Ötekiler reddedilir.
- `friends = ["Ann"]`: `accept = "friends"` ile kastedilen oyuncular, tam oyunun yazdığı
  gibi.
- `invite = ["Bob"]`: yakındayken davet edilecek oyuncular.
- `exp_share`, `item_share`, `anyone_invites` (`true` ya da `false`): karakterin kurduğu partinin
  türü.

**[pets]** -- petler (Seçenekler, Oto. İksir).

- `call = [9001, 9002]`: petleri çağırmak için kullanılan itemlerin ID'leri.
- `attack = true`: savaşan pet, karakterin vurduğu her canavara saldırır.
- `fetch = true`: toplayıcı pet, karakterin yakınında yerde duranları getirir.

## Burada olmayanlar

- **[server]** ve **[bridge]**, oBot'un kendi programı içindir. Oyun zaten bağlıdır ve kendi
  karakterini oynar: ikisinden birini içeren bir profil reddedilir.
- **[game]** gerekmez: bot oyunun dosyalarını kendisi okur.
