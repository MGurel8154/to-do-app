// Her görevin altına "bitirdim" kutusu ekler ve işareti bu tarayıcıda hatırlar.
for (const article of document.querySelectorAll('article')) {
  const link = document.querySelector(`nav a[href="#${article.id}"]`).parentElement
  const label = document.createElement('label')
  label.className = 'bitti'
  const box = document.createElement('input')
  box.type = 'checkbox'
  box.checked = localStorage.getItem(article.id) === '1'
  const show = () => link.classList.toggle('bitti', box.checked)
  box.addEventListener('change', () => {
    localStorage.setItem(article.id, box.checked ? '1' : '0')
    show()
  })
  label.append(box, 'Bitirdim')
  article.append(label)
  show()
}
